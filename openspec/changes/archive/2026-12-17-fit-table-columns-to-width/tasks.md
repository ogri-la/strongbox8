## 1. Setup

- [x] 1.1 Run `./manage.sh setup` so the worktree has its `atk` clone, and confirm `tk.TablelistColumn` has `Stretchable` and `Width`

## 2. Column declarations (pure, `bw/ui/columns.go`)

- [x] 2.1 Write failing table tests for `validate_columns`: each rejected declaration in the spec's validation table, plus valid fit, stretch and undeclared (zero value) columns
- [x] 2.2 Add `Stretch` and `MinWidth` to `UIColumn`, with one comment at the declaration naming the two kinds, and implement `validate_columns`
- [x] 2.3 Write failing tests for `tablelist_column`: a fit column gives `Width` 0, its `MaxWidth`, `Stretchable` false; a stretch column gives `Width` = `MinWidth`, its `MaxWidth`, `Stretchable` true
- [x] 2.4 Implement `tablelist_column` and use it in `set_tablelist_cols` in place of the field copying
- [x] 2.5 Write failing tests for `stretch_titles`: one stretch column, two stretch columns, a hidden stretch column with the fallback to the last visible column, hidden trailing columns, and no visible columns
- [x] 2.6 Implement `stretch_titles`
- [x] 2.7 Add a property test that `stretch_titles` returns only visible columns, and returns at least one column whenever a column is visible
- [x] 2.8 Write failing tests for `column_hide_states`: a declared hidden column, a declared shown column, and a known column absent from the declaration
- [x] 2.9 Implement `column_hide_states`
- [x] 2.10 Write failing tests and a property test for `column_moves`, which gives the `movecolumn` moves that put the declared columns first and in order, then implement it
- [x] 2.11 Write failing tests for `first_visible_index`, which places the tree column, then implement it

## 3. Tab wiring (`bw/ui/gui.go`)

- [x] 3.1 Add an Xvfb integration test helper that reads a tab's visible column widths (`columnwidth <col> -total`), each column's `-hide` state and the table header's width, skipped when there is no X display as in `gui_live_test.go`
- [x] 3.2 Write a failing integration test confirming the visibility fault: a column declared hidden in a tab's first declaration is shown, and a column hidden and then declared visible stays hidden
- [x] 3.3 In `SetColumnAttrs`, set `-hide` on every column from `column_hide_states` and remove the `ToggleColumnHide2` call
- [x] 3.4 Write failing integration tests for the `bw/table-column-fitting` scenarios: wide table, details pane closing, two stretch columns, table narrower than the minimum, stretch column hidden and shown again, redeclaring keeps a user's width, undeclared column is a fit column
- [x] 3.5 In `SetColumnAttrs`, validate the declaration before any change, logging at ERROR and panicking with "programming error" on failure
- [x] 3.6 In `SetColumnAttrs`, after hiding and moving, set `-stretchable` on every column by its current index, found by title, from `stretch_titles`, through the widget's `-stretch` option, and move the tree column to the first visible column
- [x] 3.7 Remove the commented-out `columnconfigure` block from `SetColumnAttrs`, and order columns with `column_moves`
- [x] 3.8 Apply the same layout when rows add columns to a tab that declares none, so its last column stretches
- [x] 3.9 Write integration tests for interactive resizing that drive the header label bindings with a real pointer through `xdotool`, skipped when it is not installed: drag a fit column narrower, drag one of two stretch columns, drag the only stretch column narrower and then narrow the table, and double-click a label's right border to right-size; assert the outcomes in the interactive resizing scenarios
- [x] 3.10 Make the integration tests pass

## 4. Strongbox declarations (`strongbox/main.go`)

- [x] 4.1 Write a failing test that the installed, search and files tab declarations pass `ui.ValidateColumns` and declare exactly one stretch column each, with the widths in the strongbox/gui spec table
- [x] 4.2 Export `validate_columns` as `ValidateColumns`, so a provider can check its declarations in its own tests
- [x] 4.3 Declare description as the stretch column of the installed tab (`MinWidth` 20, `MaxWidth` 100) and the search tab (`MinWidth` 30, `MaxWidth` 100), and name as the stretch column of the files tab (`MinWidth` 30)
- [x] 4.4 Review each tab's `MaxWidth` values against real catalogue data and adjust them
- [x] 4.5 Write an Xvfb test for the strongbox/gui scenarios: the installed tab fills its width, description hidden through `ui-selected-columns` falls back to the last shown column, and a narrow window keeps the name and version widths
- [x] 4.6 Extend the installed-columns assertion in `main_workflow_test.go` to read the table's `-hide` state, not only the declaration

## 5. Finish

- [x] 5.1 Run `./manage.sh test` and the `revive` linter, and fix any failures
- [x] 5.2 Run the application, then resize the window, open and close the details pane, and drag and right-size columns on each tab to confirm no blank space remains
- [x] 5.3 Add a CHANGELOG entry for column fitting
