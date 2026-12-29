# Design

## Context

See proposal.md for the motivation. What shapes the approach:

- An item gives a table its cells as text, `ItemInfo.ItemMap() map[string]string`. The table sorts that text.
- An addon with an invalid nfo file is always ignored, so a damaged file never exposes an addon the user had protected. That stays.

## Goals / Non-Goals

**Goals:**

- Sorting by value is a boardwalk mechanism that knows nothing about addons.
- No change to the `atk` fork.

**Non-Goals:**

- Raw, typed data for items. Properties (section 4) needs that, and sort values may later be derived from it.

## Decisions

### An item may give sort values

- `core` gets an optional interface, `SortableItem`, with `ItemSortMap() map[string]string`: column to sort value. Sort values order as text.
- Two pure helpers in `core` make them: a zero-padded integer of zero or more, and a UTC timestamp. Blank for a zero time.
- The data is a map from key to display text, with a second map from key to sort text. Most items need only the first, so the second is optional.
- In a column that has sort values, every cell with text holds `<sort value>\x1f<text>`. A Tablelist `-formatcommand` shows only what follows the first separator. Tablelist sorts the whole cell and measures what is shown. Other columns are unchanged.
- `GUITab.row_cells`, which searching reads, keeps the text alone. `GUITab.RowCell` reads the table itself and is only used by tests. It returns the text shown.
- `bw/gui-text-safety` requires text to be shown exactly as given, so a separator within the text is kept. Separators are only removed from the sort value, which defaults to the text when an item gives none.

A prototype with the bundled Tablelist 7.6 sorted, displayed, measured and updated cells correctly.

Alternatives:

- `-sortmode integer`: fails on blank cells, and does nothing for dates or sizes shown as text.
- `-sortmode dictionary`: orders downloads, but not "3 weeks ago" or "900 KiB".
- Hidden columns holding the sort values: the sort arrow shows on the wrong column, and the column list doubles.

### Size is measured when an addon's directory is loaded

- `InstalledAddon` gets a size in bytes: the sum of its regular files, not following symbolic links. `Addon` sums its directories and replaces the unused `Size string`. It is shown with `http_utils.FormatSize`, which today only uses a unit for exact multiples, and shows anything else in bytes. It is changed to give one decimal place. The download limits it already describes are exact multiples, so those stay the same. The unpacked size of a zip that is too large is now shown in units, previously in bytes.
- `Benchmark_LoadAllInstalledAddons`, 100 addons with 5,000 files on a warm disk: 14 ms without measuring, 40 ms with it. A file that cannot be read is skipped.
- Alternative: measure in the background. Rejected, it adds state for a small saving.

### Game version falls back to every version declared

- When no `.toc` suits the game track, the versions of all of the primary directory's `.toc` files are joined. This only affects what is shown, never which update is chosen.
- `DEFAULT_INTERFACE_VERSION` is unused and is deleted.

### Follow-up after an addon stops being ignored

- `StopIgnoringAddons` and the new `FixAddonMetadata` share a step: reload the addons dir, `Reconcile`, then check the affected addons for updates. `SwitchSource` already does this.
- Affected addons are found again by directory name, not result ID: deleting an nfo file removes the group ID the ID was made from.
- The addons dir is reloaded before the check starts, so the row stops being shown as ignored at once. The check is a job with progress, as "Check for updates" is.

### Fix metadata re-reads the file before deleting it

- Under the addons dir's lock, each directory's nfo file is read again and deleted only when that read fails as invalid. The state on screen may be old.
- A file that cannot be opened, for example for lack of permission, is an error and is not deleted.

### Errors say "metadata", log messages say "nfo (metadata)"

- Any error may reach a dialog, so no error text says "nfo". The message of a log entry at INFO and above says "nfo (metadata)", and its error attribute says "metadata".
- A test reads the source and checks the text given to `errors.New`, `fmt.Errorf` and `slog`, so new messages are covered too.
- Refusals about an invalid nfo file wrap `ErrMetadataDamaged`, which names "Fix metadata". The file is named in the log.

### Command line

- `parse_logging_level` becomes a pure `parse_args`, returning a struct of options. `main` prints the version before anything else starts.
- `NO_COLOR` is read once when the logger is made and passed to `tint.Options.NoColor`.

## Risks / Trade-offs

- [Something reads a cell from Tablelist and gets the sort value too] → Only `RowCell` reads cells today. A test asserts what it returns for a cell with a sort value.
- [Measuring happens on every load of an addons dir: at startup, and after each change to an addon] → About 27 ms per 5,000 files on a warm disk. A cold disk and Windows were not measured.
- [Formatting every cell slows a large table: the search tab has over 6,000 rows] → The command is set only on columns that have sort values. A task compares loading the full catalogue before and after.
- [Fix metadata loses a pin or ignore flag written in a damaged file] → It is only done when the user asks, and the INFO log names each file deleted.
