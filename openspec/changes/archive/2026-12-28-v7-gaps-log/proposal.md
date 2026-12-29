# Proposal

## Why

Strongbox takes the safest path and warns the user, instead of asking. Those warnings only reach the terminal, so most users never see them: a failed update check, a refused install, an update for another game track. This is section 3 of `docs/v7-feature-gaps.md`.

## What Changes

- **The log is kept.** It is a list of messages. A message may carry metadata, such as the ID of the result it is about. Everything below is a filter or a count over that list, as in strongbox 7. `Result` does not change and holds nothing from the log.
- **Log tab (1h).** Lists the messages, newest first, with a level filter showing counts, coloured warnings and errors, and the search box.
- **Show log (7g).** On any row's context menu. Opens the log tab showing only messages about that row and the rows below it.
- **Warnings column (8f, 16f).** How many warnings and errors the log has about a row and the rows below it. It appears where strongbox 7's status button did.
- **Status bar count (2h).** Shows how many warnings and errors there are. Clicking it opens the log tab. This replaces strongbox 7's split pane.
- **Warnings while installing from a file (5h)** are about the installed addon, as for any other install.
- **Update warning (5k).** A warning is logged when an update is for another game track.
- **Mismatched game tracks.** Installing from search, a URL or a zip file follows one rule. A strict addons dir refuses, a relaxed one installs the nearest and warns.
- **`--debug` (3j)** writes a log file that is safe to share in a public issue tracker. The Cache menu gains "Clear log files", and "Clear all" includes them (1c).
- **Log levels are reviewed.** Every message at INFO and above is now something the user reads.

## Capabilities

### New Capabilities

- `bw/log`: what is recorded, counting and filtering by result, the log tab and the log file.

### Modified Capabilities

- `strongbox/addon-installation`: game tracks are checked wherever an addon comes from.
- `strongbox/update-checking`: a warning for updates for another game track.
- `strongbox/installed-addon-loading`: what messages from loading are about.
- `strongbox/gui`: the log tab, the warnings column and "Clear log files".
- `strongbox/startup`: the `--debug` option.
- `bw/http-cache`: a repeated request is not a warning.

## Impact

- `bw/core`: the log and its `slog` handler.
- `bw/ui`: the log tab, a level filter, the count in the status bar and in rows, one context menu item for every tab.
- `strongbox/src`: messages name the result they are about, and local zip files have their `.toc` files read before installing.
- `strongbox/main.go`: `--debug`, and connecting the logger to the application.
- The TODOs "Audit log levels" and "Don't create logs directory unless writing to filesystem" are resolved and removed.
- No new dependencies.

## Non-goals

- A warning that an update comes from another host (6k). It cannot happen: an addon's updates always come from the host it was installed from.
- Listing an item's messages in Properties. That is section 4.
- Other status bar text: addon counts and the request quota (3h, 4h). That is section 7.
- Keeping the log between runs, other than with `--debug`.
- The changelog. It is updated once all the sections are done.
