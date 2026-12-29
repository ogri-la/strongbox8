# Tasks

Write each test first and see it fail.

## 1. Raw data (boardwalk)

- [x] 1.1 Add `core.RawData`. Verify: tests for order, nesting, empty values, lists of plain values, times, and an item that cannot be turned into JSON. Property test that the same item always gives the same result.
- [x] 1.2 Give log rows their data. Verify: test that the message, level, details and item ID are there.

## 2. The panel (boardwalk)

- [x] 2.1 Show Properties in the side panel for one selected row, and disable the menu item otherwise. Verify: GUI tests for an addon-like item, a file and a log row. Add the panel to `check_not_evaluated`.
- [x] 2.2 Follow the selection and changes to the item. Verify: GUI tests for another row, a changed item with a row expanded, a removed item, and several rows selected.
- [x] 2.3 Share the panel with forms. Verify: GUI tests for closing and submitting a form with Properties open before, and not open before. The column fitting tests still pass.
- [x] 2.4 Add buttons for the enabled services, and "Show log". Verify: GUI test that they are the enabled services in order, and change with the item.
- [x] 2.5 Add "Copy as JSON". Verify: GUI test that reads the clipboard.

## 3. Links

- [x] 3.1 Add `App.OpenLink`. Verify: tests with the command recorded, not run, for each scenario, a path that does not exist, and each operating system's command.
- [x] 3.2 Show links in the panel and open them on a click. Verify: GUI test of which values are links.
- [x] 3.3 Use it for strongbox's "Browse". Verify: workflow test that records the link.

## 4. Strongbox

- [x] 4.1 Add `WebURL` for each source and list them in an addon's data. Verify: property test of the round trip for each source, and a test with two sources.
- [x] 4.2 Start "Set game track" and "Set strictness" at the current value. Verify: workflow test on a relaxed classic addons dir.

## 5. Finish

- [x] 5.1 Record this section's decisions in `docs/v7-feature-gaps.md` and mark its items. Verify: read the diff.
- [x] 5.2 Run `./manage.sh test`, `./manage.sh lint` and `openspec validate v7-gaps-properties --strict`. Verify: all exit 0.
- [x] 5.3 Run the built app under Xvfb with `XDG_CONFIG_HOME` and `XDG_DATA_HOME` set to a throwaway profile. Verify: screenshots of Properties for an addons dir, an addon, a `.toc` file and a log message, and of a form opened from it. No link is clicked.
