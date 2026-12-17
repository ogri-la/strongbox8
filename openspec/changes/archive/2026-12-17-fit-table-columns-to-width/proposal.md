## Why

The tablelist in each GUI tab does not fill the available horizontal width. Resizing or right-sizing a column, closing the details pane or hiding a column leaves blank space to the right of the last column, while a column such as description, where truncation is acceptable, stays narrow. Some columns hold values the user must be able to read (name, versions) and others hold prose that can be shortened, but a column declaration cannot say which is which.

Tablelist 7.6, the version bundled in `bw/ui/tcl-tk`, supports this natively: a stretchable column (`-stretchable`) takes a share of any blank space, and a column with a static `-width` keeps that width as its base, so it shrinks back to its base before the table scrolls horizontally. Tablelist has no `-minwidth` option, so the base width of a stretchable column takes the role of a minimum width. No change to the `atk` fork is needed.

## What Changes

- `bw/ui.UIColumn` gains two fields:
  - `Stretch`, which marks a column that takes the blank space;
  - `MinWidth`, the narrowest width, in characters, of a stretch column in automatic layout.
- A column is one of two kinds:
  - a **fit** column (the default) is as wide as its widest value and header, capped by `MaxWidth` when set. Its values are not truncated by automatic layout.
  - a **stretch** column rests at `MinWidth`, takes a share of any blank space and truncates its values when they are wider than the column.
- Column declarations are validated. A declaration that Tablelist cannot honour is a programming error: `MinWidth` without `Stretch`, `Stretch` without `MinWidth`, negative widths, `MinWidth` greater than `MaxWidth`, and a missing or repeated title.
- When no declared stretch column is visible, for example because the user hid description through `ui-selected-columns`, the last visible column stretches so no blank space remains.
- After the user resizes or right-sizes a column, the stretch columns take or give back the difference, so the columns still fill the table. A stretch column the user drags uses the dragged width as its new base.
- A declared column's visibility is applied to the table on every declaration. Reading `SetColumnAttrs` and `set_tablelist_cols`, a column declared hidden in a tab's first declaration is created visible, and no path shows a hidden column again. Choosing the stretch columns depends on the table's hide state matching the declaration, so this is fixed here.
- Strongbox declares its stretch columns: description on the installed and search tabs, name on the files tab. Its maximum widths, which were placeholders, are reviewed against the catalogue's data.

## Capabilities

### New Capabilities

- `bw/table-column-fitting`: how a GUI tab's columns share its horizontal width: fit and stretch columns, minimum widths, the fallback stretch column, applying declared visibility, validation of column declarations and behaviour after interactive resizing.

### Modified Capabilities

- `strongbox/gui`: a new requirement names the stretch column of each strongbox tab. Existing requirements are unchanged.

## Impact

- `bw/ui/columns.go` (new): `UIColumn` and the pure functions that validate a declaration, map a column to a `tk.TablelistColumn`, order columns, choose the stretch columns and the hidden ones.
- `bw/ui/gui.go`: `set_tablelist_cols` and `SetColumnAttrs`, and `GUITab.ColumnOption`, `GUITab.ColumnWidth` and `GUITab.BlankWidth`, which read a tab's column layout for tests in other packages.
- `strongbox/main.go`: column declarations of the installed, search and files tabs, as functions a test can check.
- Tests: unit tests for the pure functions and validation, and Xvfb integration tests in `bw/ui` that measure column widths through `columnwidth -total`.
- No new dependencies. The `atk` fork already exposes `TablelistColumn.Stretchable` and `Width`.
- Out of scope: saving column widths across restarts, and keeping a column at its minimum width when the user drags it narrower.
