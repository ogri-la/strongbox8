# Tasks

Write each test first and see it fail.

## 1. Filters (boardwalk)

- [x] 1.1 Match a row against a set of filters. Verify: unit tests of each kind, any and all, a blank cell and nothing chosen, and a property test that adding a filter never shows more rows.
- [x] 1.2 Search and filter rows again as they are added or changed. Verify: GUI tests for both, the log tab, and a benchmark of loading 6,139 rows during a search. Result (`Benchmark_load_during_search`): 3.3 s, against 2.8 s with no search.
- [x] 1.3 Add `TabParts.FilterList`, its controls and "Clear". Verify: GUI tests of each control, the values of a menu as rows come and go, and an unknown column.
- [x] 1.4 List a cell's values when it is clicked, for the same tab or another. Verify: GUI tests with the real pointer, a blank cell and a cell with one value.
- [x] 1.5 Clear the filters when a provider searches a tab. Verify: GUI test.

## 2. Buttons and messages (boardwalk)

- [x] 2.1 Buttons that act on the selected rows. Verify: GUI tests of the count, no selection, rows the service does not apply to, and a changed selection.
- [x] 2.2 A message when no row matches. Verify: GUI test with a search, a filter, an empty table and a match again.

## 3. Search tab (strongbox)

- [x] 3.1 Declare the filters, "Install selected" and the messages. Verify: workflow tests of starred, host and tag, then "Find similar" with a filter on.
- [x] 3.2 Star and install columns, and dimmed rows. Verify: tests of an addon that is installed, not installed, and with no addons dir, and that a click installs one.
- [x] 3.3 Show source and updated date, offer the columns and keep them. Verify: tests of the settings, and a workflow test that reads the file.
- [x] 3.4 Separators in downloads. Verify: unit tests of 0, 999, 1,000 and 10,602,207, and that sorting is still by value.
- [x] 3.5 Click a tag in the installed tab. Verify: workflow test of the tab shown and its rows.
- [x] 3.6 Measure starring with "starred only" on and the full catalogue. Verify: recorded here, and fixed if it is noticeable. Result with 12,278 addons: 0.3 s, left as it is.

## 4. Finish

- [x] 4.1 Record this section's decisions in `docs/v7-feature-gaps.md` and mark its items. Verify: read the diff.
- [x] 4.2 Run `./manage.sh test`, `./manage.sh lint` and `openspec validate v7-gaps-search --strict`. Verify: all exit 0.
- [x] 4.3 Run the built app under Xvfb with `XDG_CONFIG_HOME` and `XDG_DATA_HOME` set to a throwaway profile: each filter, a tag from both tabs, both ways to install, and a restart. Verify: screenshots.
