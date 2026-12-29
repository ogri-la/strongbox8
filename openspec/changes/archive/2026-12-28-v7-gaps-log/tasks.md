# Tasks

Write each test first and see it fail.

## 1. The log (boardwalk)

- [x] 1.1 Add the list of log items, `core.About` and the `slog` handler. Verify: tests for metadata, the limit, which DEBUG messages are recorded, logging from inside a state update, and logging from several goroutines with `-race`.
- [x] 1.2 Count by item ID and level, and restart counts. Verify: tests for each scenario, and a restart of a result that also covers those below it.
- [x] 1.3 Announce new messages, and have `WaitForIdle` wait for them. Verify: test that a message logged is visible after `WaitForIdle`.

## 2. The GUI (boardwalk)

- [x] 2.1 Add the log tab with its columns, colours, level choices with counts, and search. Verify: GUI test of the order and of each level choice.
- [x] 2.2 Add "Show log" to the context menu of every tab, and the bar with "Show all". Verify: GUI test with messages about a row, its child and another row.
- [x] 2.3 Add the warnings column. Verify: GUI tests for a message about a child, a restart, and a result replaced under the same ID, with no state update made.
- [x] 2.4 Add the count to the status bar. Verify: tests of its text for none, one and several, and that clicking it opens the log tab at the right level.
- [x] 2.5 Stop updating the log tab after an error drawing it. Verify: test that a failing draw is attempted once.
- [x] 2.6 Measure logging 5,000 messages with the full catalogue loaded. Verify: a benchmark, recorded here. With 12,000 results in state, 5,000 messages take 2.3 s to log and show, and one more takes 23 ms.

## 3. Log file (boardwalk)

- [x] 3.1 Add `sanitise` and the file handler with its header. Verify: tests for each scenario, a property test over random paths and names, the file's mode, and that nothing is created without the option.
- [x] 3.2 Add `--debug`. Verify: test of the options read, and that DEBUG messages reach the terminal and the file.
- [x] 3.3 Add "Clear log files" and include it in "Clear all". Verify: the file being written is kept.

## 4. What messages are about (strongbox)

- [x] 4.1 Return the loader's messages and log them where the results are made. Verify: tests for each row of the table in the spec, and that planning an install logs none of them.
- [x] 4.2 Name the addon in messages about one: checking, installing, updating, pinning, ignoring and removing. Verify: a failed check is about its addon.
- [x] 4.3 Restart, then reload: everything on Refresh, one addon when the user changes or checks it. Verify: "Fix metadata" and a successful second check clear the mark, and starting keeps it.
- [x] 4.4 Log the warning for an update for another game track. Verify: test for it, and that updating clears it.
- [x] 4.5 Name the installed addon in warnings from installing. Verify: test with the Auctioneer bundle, whose addon changes ID when installed.
- [x] 4.6 Show the warnings column for `uber-button`. Verify: GUI test that the default columns show it.
- [x] 4.7 Review the level and wording of every message at INFO and above. Verify: a table of the changes in this file, and the wording test still passes.

  | message | was | now | why |
  |---|---|---|---|
  | app started, with the whole app | INFO | DEBUG | internal, and it printed Go values |
  | downloading (a host's answer) | INFO | DEBUG | two for every addon checked. Downloading files stays at INFO |
  | loading settings | INFO | DEBUG | internal |
  | configuring embedded theme editor | INFO | DEBUG | development only |
  | properties | INFO | DEBUG | the menu item does nothing yet |
  | setting active tab | INFO | DEBUG | internal |
  | addon with no 'Title' value found | WARN | DEBUG | the user cannot fix it. The row shows the directory name and a `*` |
  | addon not changed, its nfo file is invalid | WARN | DEBUG | the user is told in a dialog, and loading the addon warns |
  | form is invalid | WARN | DEBUG | the form shows it |
  | stopping gui | WARN | DEBUG | not a problem |
  | failed to parse timestamp | WARN | DEBUG | one per catalogue entry, the user cannot fix it |
  | service failed | WARN | INFO | the user is told in a dialog, and what failed has its own message |
  | request failed, trying again | WARN | INFO | only a problem when every attempt fails |
  | no addons directory selected | WARN | INFO | normal the first time strongbox starts |
  | failed to download release.json | WARN | INFO | the release is still classified by other means |
  | display cannot paint off screen, and its table | WARN | INFO | the user cannot fix it |
  | "will also install", for a suspicious bundle | INFO | WARN | the user may not want the extra addons |

## 5. Game tracks (strongbox)

- [x] 5.1 Name the game tracks an addon has when none suits. Verify: tests of the message.
- [x] 5.2 Follow strictness for URLs, and warn when a relaxed addons dir installs another game track. Verify: tests for strict and relaxed from search and from a URL, and that a refused URL adds nothing to the user catalogue.
- [x] 5.3 Read a local zip's game tracks and check them. Verify: tests for each scenario, a `.toc` over 1 MiB, and that zips downloaded from a host are not checked.

## 6. Finish

- [x] 6.1 Record this section's decisions in `docs/v7-feature-gaps.md` and mark its items done. Remove the two TODOs. Verify: read the diff.
- [x] 6.2 Run `./manage.sh test`, `./manage.sh lint` and `openspec validate v7-gaps-log --strict`. Verify: all exit 0.
- [x] 6.3 Run the built app with a throwaway profile under Xvfb: a damaged addon, a failed check, "Show log", the count and `--debug`. The refused zip is a step of the GUI workflow test, which fills in the form. Verify: screenshots, and search the log file for the real user name, home directory and computer name.
