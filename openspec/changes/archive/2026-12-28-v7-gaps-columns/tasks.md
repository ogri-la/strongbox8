# Tasks

Write each test first and see it fail.

## 1. Table layout (boardwalk)

- [x] 1.1 Read a layout from a table and apply one. Verify: GUI tests for order, hidden columns, sorting by two columns, an unknown column, and that applying one reports nothing.
- [x] 1.2 Report changes by sorting, dragging and hiding. Verify: GUI tests using the table's own events, and that a drag survives another column being hidden.
- [x] 1.3 Add the column menu, from a heading and from "View > Columns". Verify: GUI tests of its items and ticks, a preset then a change, the last column, "No sorting", and a tab that offers no choice.
- [x] 1.4 Sort again after rows are added or changed. Verify: GUI tests with a row that belongs in the middle, a renamed row that is selected, expanded rows, and rows below another. The flicker tests still pass.
- [x] 1.5 Measure starring one addon with 6,126 rows sorted in the search tab. Verify: a benchmark before and after, recorded here. Result (`Benchmark_sorted_table`): 0.25 s when the value sorted by changes, 0.03 s otherwise.

## 2. Buttons, messages and searching (boardwalk)

- [x] 2.1 Add `Provider.Tabs()` and place the buttons it declares. Verify: tests of a button that follows its service, an unknown service, an unknown tab, a provider that failed to start, and that the bar keeps its height.
- [x] 2.2 Show the message declared for an empty tab. Verify: GUI test before and after the first row, and with every row hidden by a search.
- [x] 2.3 Add the action that searches a tab. Verify: GUI test of the tab shown, the search text and the rows.
- [x] 2.4 Draw the row of the item in use in bold. Verify: GUI test as the tag moves from one row to another.

## 3. Cells (boardwalk)

- [x] 3.1 Run a column's services when its cell is clicked. Verify: GUI tests with real clicks: the first that applies, none that applies, several rows selected, Shift, and released elsewhere.
- [x] 3.2 Add tooltips. Verify: GUI tests with the real pointer: shown, moved to another cell, left the table, the row removed while it is shown, and near the edge of the screen.
- [x] 3.3 Replace the warnings column with the status column. Verify: unit tests of putting one together, and GUI tests of the counts, a replaced result, sorting, the tooltip and the click.

## 4. Progress

- [x] 4.1 Let a job be about a result, and announce only whole percentages. Verify: tests of the status bar's text, and of the number of announcements for a 10 MB download.
- [x] 4.2 Report the bytes read by `DownloadFile`. Verify: tests with a known size, an unknown size and an unchanged file.
- [x] 4.3 Draw the bars. Verify: GUI tests of a sort, a search, a busy row, a replaced result, both clicks on a bar and the end of the job.
- [x] 4.4 Give each addon being updated or re-installed a job. Verify: tests that every addon has one from the start, and none is left after a failure, a skip or a panic.
- [x] 4.5 Measure 100 addons downloading together. Verify: a benchmark, recorded here, and that the table can still be scrolled. Result (`Benchmark_progress`): the longest wait while scrolling is 51 ms.

## 5. Settings (strongbox)

- [x] 5.1 Keep the order of `ui-selected-columns`, and add `ui-sort-columns`. Verify: tests of reading and writing, a wrong type, an unknown column, and names mapped both ways for every column.
- [x] 5.2 Replace the old default columns only when importing from strongbox 7. Verify: tests of an import, and of a strongbox 8 file with those columns.

## 6. The installed tab (strongbox)

- [x] 6.1 Offer the columns and presets, and save changes. Verify: workflow test that chooses a preset, sorts, and reads the settings file, then starts with it.
- [x] 6.2 Declare "Update all", and disable it with nothing to update. Verify: workflow test as an update is found and installed.
- [x] 6.3 Tag the selected addons dir. Verify: test that selecting another moves the tag.
- [x] 6.4 Show starring on installed addons, with the star column, clicking it, and "Unstar". Verify: tests for star then unstar, an addon with no match, and an addon known only from the user catalogue.
- [x] 6.5 Add "Find similar" and the welcome message. Verify: workflow tests.
- [x] 6.6 Give addons their status marks. Verify: tests of ignored, pinned, an update, and all with a warning.
- [x] 6.7 Check strongbox 7's patch names against the Warcraft Wiki, add those missing since, and show them. Verify: tests of an exact match, `major.minor`, the expansion, Forever, several versions and none.

## 7. Finish

- [x] 7.1 Record this section's decisions in `docs/v7-feature-gaps.md` and mark its items. Verify: read the diff.
- [x] 7.2 Run `./manage.sh test`, `./manage.sh lint` and `openspec validate v7-gaps-columns --strict`. Verify: all exit 0.
- [x] 7.3 Run the built app under Xvfb with `XDG_CONFIG_HOME` and `XDG_DATA_HOME` set to a throwaway profile: no addons dir, each preset, a drag, a sort by two columns, a star, both tooltips, an update of several addons, and a restart. Verify: screenshots and the settings file.
