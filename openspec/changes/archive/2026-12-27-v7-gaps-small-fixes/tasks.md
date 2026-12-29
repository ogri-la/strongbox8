# Tasks

Each task starts with a failing test, and is complete when that test and `./manage.sh test` pass.

## 1. Sort by value (bw)

- [x] 1.1 Add the optional `SortableItem` interface and the integer and time helpers to `bw/core`. Verify with unit tests, including zero, zero times and a property test that text order equals value order.
- [x] 1.2 Build cells with sort values and set the format command on the columns that have them, on insert and on update. Verify with GUI tests for each scenario in `bw/table-sorting`, and that text holding the separator is shown unchanged.
- [x] 1.3 Compare the time to show the full catalogue on the search tab before and after 1.2. Record both numbers here.
  - `Benchmark_add_rows`, 6,126 rows: 2.77 s to show them before, 2.94 s after. 350 ms to sort them before, 404 ms after.

## 2. Columns (strongbox)

- [x] 2.1 Give sort values for downloads, created date and updated date on addons and catalogue addons. Verify with a GUI test that sorts the search tab by downloads.
- [x] 2.2 Measure each addon directory, sum it for the addon, show it and give its sort value. Give `FormatSize` one decimal place. Verify with tests for a size between units, a bundle, a symbolic link and an unreadable file.
- [x] 2.3 Fall back to every declared version when no `.toc` suits the game track, and delete `DEFAULT_INTERFACE_VERSION`. Verify with table tests for `11507` in a retail dir, several `.toc` files and `00000`.

## 3. Ignoring and metadata (strongbox)

- [x] 3.1 Match and check addons after they stop being ignored. Verify with tests for an update found without a refresh, and for an unreachable host.
- [x] 3.2 Add `FixAddonMetadata` and the "Fix metadata" service. Verify with a test per scenario in `strongbox/nfo-files`, and a GUI test of when the menu entry is enabled.
- [x] 3.3 Reword errors shown in dialogs and messages logged at INFO and above. Verify with a test that no refusal involving an invalid nfo file mentions "nfo", and that the load WARN says "nfo (metadata)".
- [x] 3.4 Remove the TODO "Delete corrupt NFO data on read failure" and X5 from `docs/security-review.md`. Verify nothing else refers to X5.

## 4. Command line

- [x] 4.1 Add `--version`. Verify with unit tests of `parse_args`, and by running the built binary with `DISPLAY` unset.
- [x] 4.2 Honour `NO_COLOR`. Verify with a test of the logger's output with it set, empty and unset.

## 5. Integration

- [x] 5.1 Run `./manage.sh test` and `./manage.sh lint` with `DISPLAY` unset. Verify both pass.
- [x] 5.2 Run strongbox under Xvfb with temporary directories and check, by screenshot, the size and WoW columns, sorting, and "Fix metadata" on a damaged addon.
- [x] 5.3 Mark the finished items in `docs/v7-feature-gaps.md`. Verify each of 9f, 13f, 11i, 7k, 2j, 5j and "Fix metadata" is marked.
