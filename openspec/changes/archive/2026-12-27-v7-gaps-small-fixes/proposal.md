# Proposal

## Why

Comparing strongbox 8 with strongbox 7 found features that are present but do not work, and small ones that are missing. This is section 1 of `docs/v7-feature-gaps.md`. The larger sections build on some of these, such as saving the sort order of a table.

## What Changes

- The size column shows an addon's size. It is always blank today (9f).
- The WoW column shows the versions an addon declares even when none suits the addons dir's game track. It is blank today (13f).
- Downloads, sizes and dates sort by value. They sort as text today, so 11816 comes before 23 (11i).
- "Stop ignoring" matches the addon with the catalogue and checks it for updates (7k).
- "Fix metadata" is added to an addon's context menu. It deletes nfo files that are invalid, which today leave an addon stuck until the user deletes them by hand.
- Dialogs say "metadata" instead of "nfo". Log messages at INFO and above say "nfo (metadata)".
- `--version` prints the version and exits (2j).
- `NO_COLOR` turns off colour in the log (5j).

## Capabilities

### New Capabilities

- `bw/table-sorting`: how the rows of a table are ordered when the user sorts by a column whose text does not order the way its values do.

### Modified Capabilities

- `strongbox/gui`: the size and game version columns, "Fix metadata" in the context menu, columns that sort by value, and the wording of dialogs.
- `strongbox/nfo-files`: an invalid nfo file can be deleted, only when the user asks.
- `strongbox/addon-ignoring`: an addon no longer ignored is matched and checked for updates.
- `strongbox/startup`: the version option and `NO_COLOR`.

## Impact

- `bw/core`, `bw/ui`: items may give a value to sort by. No change to the `atk` fork is needed.
- `bw/http_utils`: `FormatSize` shows any size in units, not only exact multiples.
- `./manage.sh lint` works again. Two suggestions of `go fix` for one line of `zip.go` conflicted, which stopped it.
- `strongbox/src`: `addon.go`, `catalogue.go`, `protect.go`, `provider.go`, `nfo.go`, `install.go`.
- `strongbox/main.go`: command line options and the logger.
- The TODO "Delete corrupt NFO data on read failure" and X5 in `docs/security-review.md` are resolved and removed.

## Non-goals

- Telling users of an alpha about newer alphas (1n). This repository is merged into `ogri-la/strongbox`, which is already checked, once strongbox 8 is stable.
- Showing why an addon is ignored in the GUI, and the log tab. That is section 3.
- Choosing columns, presets and saving the sort order. That is section 5.
- The changelog. It is updated once all the sections are done.
