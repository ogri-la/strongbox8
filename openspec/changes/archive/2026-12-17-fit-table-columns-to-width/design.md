## Context

See proposal.md for the motivation and specs for the required behaviour.

Columns are declared by a provider through `GUITab.SetColumnAttrs([]UIColumn)` in `bw/ui/gui.go`. `UIColumn` holds `Title`, `HiddenTitle`, `Hidden` and `MaxWidth`. `set_tablelist_cols` creates a `tk.TablelistColumn` for each column that does not exist yet, with `Width` 0 (dynamic) and `MaxWidth` copied across, and never changes a column that already exists. Columns also appear when rows carry keys the tab did not declare (`build_treeview_row` appends a bare `UIColumn{Title: key}`).

Relevant Tablelist 7.6 behaviour, read from `bw/ui/tcl-tk/tablelist7.6`:

1. `-stretchable` (column) and `-stretch` (widget) are tied. `tablelist::stretchColumns` runs when the header is resized. It gives the blank space to stretchable, non-hidden columns in proportion to their pixel widths. The delta is clamped at 0, so stretching never makes a column narrower than its requested width.
2. A positive `-width` is a static width in average characters. A width of 0 is dynamic: the widest viewable value or header, capped by `-maxwidth`. `-maxwidth` has an effect only on a dynamic column.
3. There is no `-minwidth` option.
4. While a column is dragged, `labelB1Motion` sets its static width to the dragged width and its share to 0. On release, `labelB1Up` handles a stretchable column in one of two ways. When another stretchable column can take the difference, it computes a new base so that base plus share equals the dragged width. When the dragged column is the only stretchable one, the new base is the dragged width, and `stretchColumns $win $col` then gives it all the blank space again, so it fills the table at once.
5. Right-sizing (Button-3 on a label, or double-click on its right border) sets `-width 0`, which makes the column dynamic.
6. The `-stretch` list follows column insertions, deletions and moves, including moves the user makes by dragging a header.

The latest release is Tablelist 7.13. Its changelog for 7.7 to 7.13 adds no `-minwidth` option and does not change column stretching or the resize bindings, so this change does not upgrade Tablelist. An upgrade is a separate change, because the local patches in `bw/ui/tcl-tk/tablelist-patches` must be checked against the new version.

`SetColumnAttrs` hides a column only when it changes from shown to hidden between two declarations (`ToggleColumnHide2`), and `set_tablelist_cols` never sets `-hide`. A column declared hidden in a tab's first declaration is therefore created visible, and no path shows a hidden column again. Tablelist stretches by its own hide state, so this must be fixed before stretch columns can be chosen from the declaration.

The `atk` fork already has `TablelistColumn.Stretchable` and `Width`. `ColumnConfigureEx` sends every bool field, so `-stretchable 0` is sent explicitly for fit columns. Tests read widths with `tk.MainInterp().EvalAsString("<tbl> columnwidth <col> -total")`, so `atk` needs no change.

## Goals / Non-Goals

**Goals:**

- Map the two column kinds onto native Tablelist options, with no width arithmetic in Go.
- Keep the mapping and the choice of stretch columns in pure, unit-tested functions.

**Non-Goals:**

- Shrinking fit columns when the table is narrower than all columns need. The table scrolls horizontally instead.
- Holding a column at its minimum width when the user drags it narrower. That would need a `<<TablelistColumnResized>>` binding that overrides the user.
- Saving column widths across restarts.
- A minimum width for fit columns. Tablelist cannot set a minimum on a dynamic column, and a fit column is already never narrower than its values in automatic layout.

## Decisions

### 1. A stretch column is a static-width, stretchable column

A stretch column is created with `Width = MinWidth`, `MaxWidth = MaxWidth` and `Stretchable = true`. A fit column is created with `Width = 0`, `MaxWidth = MaxWidth` and `Stretchable = false`.

The static width is the stretch column's base, so it rests at `MinWidth` plus its share of the blank space, and it returns to `MinWidth` as the table narrows, before the table scrolls (Context 1). This is the only way to get a minimum width from Tablelist (Context 3). `MaxWidth` has no effect while the column is static. It caps the column after right-sizing makes it dynamic (Context 5).

Alternative: a dynamic stretchable column capped by `MaxWidth`. Rejected: its base would be its widest value up to `MaxWidth` (75 or 100 characters for description), so it would push the fit columns out of view instead of giving up width.

Alternative: compute every column's pixel width in Go on `<Configure>` and set static widths. Rejected: it duplicates `stretchColumns`, it discards the user's drags and right-sizes unless it also tracks them, and every resize would cross the Go/Tcl boundary.

### 2. Column declarations are a validated value

`UIColumn` gains `Stretch bool` and `MinWidth int`, so the two kinds are declared by data. `UIColumn` and the pure functions below live in `bw/ui/columns.go`. A pure function `ValidateColumns([]UIColumn) error` checks the rules in the spec's validation table and joins one error per invalid column. It is exported so a provider can check its declarations in its own unit tests, as strongbox does. `SetColumnAttrs` calls it before it changes anything. On an error it logs at ERROR and panics with "programming error", as `bw/ui` already does for impossible states. A declaration is fixed in provider code, so an error always means the provider is wrong and must be found by its tests, not handled at run time.

A pure function `tablelist_column(UIColumn) *tk.TablelistColumn` replaces the field copying in `set_tablelist_cols`. It is a direct table from kind to Tablelist options, so it can be tested without Tk.

Alternative: a `Kind` enum (`COLUMN_FIT`, `COLUMN_STRETCH`). Rejected: Go has no sum types, so the enum would still need `MinWidth` beside it and the same validation. A bool reads well at the declaration site (`{Title: "description", Stretch: true, MinWidth: 20}`).

### 3. One layout function applies a declaration

`apply_column_layout(tab)` applies `tab.column_list` to the table in four steps, each driven by a pure function:

1. order: `column_moves(known, wanted)` returns the `movecolumn` moves that put the declared columns first, in declared order, and the order that results. The data is a sequence, and the moves are a selection sort: each declared title is moved to its position, so every move goes left and lands on its target.
2. visibility: `column_hide_states(order, column_list)`, see Decision 4.
3. stretching: `stretch_titles(column_list)` returns the titles of the visible stretch columns or, when there are none, of the last visible column. Their indices in the resulting order are set as the widget's `-stretch` option in one call, which replaces the previous set.
4. tree column: `first_visible_index` puts the expand controls in the first visible column. Before, the tree column was always 0, which hides the controls when the first column is hidden.

`SetColumnAttrs` validates, creates missing columns, stores the declaration and calls `apply_column_layout`. When rows add columns to a tab that declares none, `add_row_to_tree` calls it too, so that tab's last column stretches.

Tablelist updates the `-stretch` set when the user moves a column (Context 6), so the set stays correct between declarations. The fallback is chosen only at declaration time: when the user drags another column to the end, the fallback column keeps stretching. This keeps the blank space filled, which is the requirement.

Alternative: `-stretch end`. Rejected: `end` can be a hidden column, and Tablelist skips hidden columns when stretching, so nothing would stretch.

### 4. Visibility is set from the declaration, not toggled

`apply_column_layout` sets `-hide` on every column from the declaration: `1` for a column marked hidden or absent from the declaration, `0` otherwise. A pure function `column_hide_states(order []string, column_list []UIColumn) []bool` gives the wanted state by index, and the existing `ToggleColumnHide2` call is removed. A column is reconfigured only when its state differs, as each change re-lays out the table. A new column is created with its declared state, so a first declaration changes nothing.

Setting the state from the declaration is idempotent, so it is correct on a first declaration, on a repeat and when a column is shown again. A toggle is correct only when the previous state is known, which is the cause of the current fault.

Alternative: keep the toggle and add a show path, as `hide_delta` does for rows. Rejected: it still depends on `tab.column_list` matching the table's state, which the first declaration breaks.

### 5. Widths apply at the first declaration, the stretch set at every declaration

`set_tablelist_cols` keeps its rule of not changing existing columns, so widths the user chose by dragging survive `SetColumnAttrs` calls, such as the one strongbox makes after loading settings. Only the stretch set of existing columns is updated, by Decision 3.

A column that rows created before the tab declared it has no declared widths. `GUITab.declared_titles` is the set of titles the tab has declared. `SetColumnAttrs` sets `-width` and `-maxwidth` from `tablelist_column` on an existing column that is not in the set, then adds every declared title to it. Without this, a description created by rows and then declared a stretch column would rest at its widest value and not give up width. The commented-out `columnconfigure` block in `SetColumnAttrs` is removed, as the mapping now lives in `tablelist_column`.

### 6. Strongbox declarations

See the strongbox/gui spec delta for the tables. Description is the stretch column on the installed and search tabs, as its values are prose. Name is the stretch column on the files tab, as it is the only visible column there.

The maximum widths were chosen from the 12,003 addons of the full catalogue and checked by running strongbox under Xvfb:

- name: 95% of labels have 29 letters or fewer, 99% have 44 or fewer. Tablelist's character is the width of "0", so 30 characters show about 40 letters. A cap of 40 made the name column about 410 px wide on the search tab and pushed the last column out of a 1200 px window.
- tags: 90% of tag lists have 39 letters or fewer. Tags are the least useful prose, so 20 characters, about 27 letters, gives description more width.
- versions: strongbox 7 allowed 250 px, about 25 characters. The combined version adds a prefix such as "(ignored) ", so it has 30.

On the installed tab, the addons dir's row shows its path as its name, so the name column is always at its cap there.

## Risks / Trade-offs

- [`ColumnConfigureEx` skips int fields that are 0] → a fit column must have `Width` 0 and it already does by default. A stretch column's `Width` is never 0 because validation requires `MinWidth` > 0.
- [Stretching is in proportion to pixel width, so the fallback column's share depends on its content width] → only one column stretches in the fallback case, so it takes all the blank space.
- [A right-sized stretch column without `MaxWidth`, such as the files tab's name, can become wider than the table] → the table scrolls horizontally, the same as for a wide fit column. Dragging it narrower, or the Shift form of right-sizing, which restores the last static width, brings it back.
- [Fit columns capped by `MaxWidth` still truncate the longest values, for example about 1% of addon names] → the caps follow the catalogue's data, see Decision 6.
- [Xvfb tests measure pixel widths that depend on the font] → assertions compare widths with each other and with the table's width, never with fixed pixel values.
- [Calling `columnconfigure -width` does not run the drag code in `labelB1Up`] → interactive resize tests drag and double-click the label's right border with a real pointer through `xdotool`, as the existing resize tests do. They skip when `xdotool` is not installed.
- [A window manager can keep a window's size, so tests that resize the window fail on a desktop] → the `bw/ui` tests narrow a table by opening the details pane and placing its sash. The strongbox test skips its narrow-window check when the window keeps its width.
- [Hidden columns the user sees today will no longer be shown, such as the search tab's source and updated-date columns] → this is the declared behaviour. Users who want them can change the declaration or `ui-selected-columns`.

## Migration Plan

No data migration. Existing `UIColumn` literals stay valid: the new fields are zero by default, which declares a fit column.
