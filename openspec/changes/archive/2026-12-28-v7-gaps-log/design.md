# Design

## Context

- 140 calls log at WARN or ERROR. Few say which addon they are about in a way code can use: some give a label, some a path.
- `addons_dir_results` is the one place that turns loaded addons into results, so the first that knows their IDs. `install_zip` also loads addons, to plan an install, and logs the same problems again.
- An addon's result ID is its group ID once strongbox has installed it, and its directory before that. Its directories and `.toc` files are results too, with IDs under the addon's. `ReloadAddonsDir` rebuilds every row.
- Every state update compares every result, about 6,000 with the short catalogue. Background jobs are kept outside state for this reason, see `bw/core/job.go`.
- Code logs from inside state updates and from the Tk thread, and the GUI logs at DEBUG for each row it draws.
- `url.URL.Redacted` hides passwords, not query strings. Checked on 2026-12-27.

## Goals / Non-Goals

**Goals:**

- The log is a list of messages, and results know nothing about it.
- One call to warn the user about something: `slog`, naming the result.

**Non-Goals:**

- A second record of problems beside the log.
- A general notification system. Nothing pops up.

## Decisions

### The log is a list, joined to results by ID

```
LogItem { Time, Level, Message, Meta { ItemID, Details } }
```

`core.About(id)` is a `slog` attribute that fills `ItemID`. Messages about a result are those whose `ItemID` is its ID. Counts are made by going through the list. The data is an append-only sequence, limited to the newest 5,000.

This is strongbox 7's model: a list of log lines, each with an optional source, filtered and counted when needed.

Alternative: problems attached to `Result`, some worked out from the item. Marks would clear without a refresh, but `Result` would have to carry them, every provider would have two ways to report a problem, and the log and the marks could disagree.

### Restarting a count

Strongbox 7 counts from the last refresh. Here a restart is a position in the list: one for everything, and one for each result restarted since. A message is counted when it is after both the position for everything and that of its result.

One rule for strongbox: **restart, then reload.** Refresh restarts everything. Checking, updating, re-installing, fixing, pinning or ignoring an addon restarts that addon and its directories. Reloading then logs whatever is still wrong. The refresh at startup does not restart anything, as the addons have just been loaded.

A repeated message is counted once, because each reload logs it again.

### The log is kept outside state

The list has its own lock. A `slog` handler adds to it and passes the record on to the terminal. `App.LogHandler(next)` returns that handler, and `main_gui` sets it as the default logger. Adding never waits, so logging inside a state update is safe.

The GUI is told with an action, as for jobs. One announcement is queued at a time. `GUIUI.WaitForIdle` also waits for the GUI to have caught up with the log.

### Counts are put on rows by the GUI

When told, the GUI counts the list once into a map from item ID to counts, adds them up the tree by `ParentID`, and rewrites the warnings cell of rows whose text changed. A row that is built or rebuilt reads the same map. No result changes, so no state update runs.

### The log tab is a tab

It is a `GUITab` whose rows are made from log items, so columns, styling and search are the ones every tab has. The context menu looks a row up in state, and in the log when it is not there.

Its hiding function is the search text, the level and a set of item IDs together. "Show log" works out the set, the selected results and everything below them, when it is chosen. A bar above the table says what the tab is limited to, with a "Show all" button.

### Drawing the log does not write to it

Drawing rows logs at DEBUG without naming a result, and those messages are not recorded at any verbosity. An error drawing the log tab would be recorded, and drawn, without end. So the first such error stops the tab from updating until the application restarts, with an ERROR in the terminal.

### Loading returns its messages

The loader returns its messages with the addons instead of logging them, as `parse_settings` and `parse_catalogue` already do. `addons_dir_results` logs them, naming the directory or the addons dir. `install_zip` no longer repeats them.

### No split pane and no dialog

Strongbox 7's split pane shows the log under the installed tab. The warnings column, the count and "Show log" give the same information. Strongbox 7 also lists warnings in a dialog after installing from a file. Here they are messages about the addon that was just installed, as for any other install.

### Game tracks

`check_game_track(addons_dir, game_tracks)` is pure and returns the game track to use, or that there is none. Search and URL installs already choose a release this way; a URL install stops overriding strictness.

The warning for a relaxed install is logged when it is installed, so it goes at the next Refresh. An addon for retail in a relaxed Forever addons dir is what the user asked for, and a permanent mark on half their addons would hide real problems.

For a zip file, `.toc` entries directly inside top-level directories are read through the same parser as installed ones, at most 1 MiB each, after the zip has passed the checks on its entries.

A strict addons dir refuses a zip whose game tracks are not known. "Strict" already means that for downloads: a release that cannot be classified is not offered.

### The log file is sanitised where it is written

One function, `sanitise(text, private)`, is applied to each formatted line, so no caller has to remember. In order: query strings, home directory, computer name, user name. The user's name is replaced only as a whole path segment. A property test checks that no private value survives as a segment.

The file is `logs/strongbox-<date>-<time>.log` in the data directory, mode `0o600`, made only with `--debug`. DEBUG messages about drawing the GUI are left out: Tk scripts and what is done to each row were 34 MB of the 34.2 MB logged in 13 seconds. The terminal still shows them. The Tk version is in one of the first messages, as it is only known once Tk has started. The GitHub token is never logged, which existing tests check.

`--debug` belongs to the application, so the decision to have no strongbox options (1j) does not apply.

### Levels

With `WARN` visible, each of the 140 calls is checked against one question: can the user do something about it, or is something they asked for not done? If not, it is INFO or DEBUG. "stopping gui" becomes DEBUG. Details that print Go values, such as `kvs="map[…]"`, are removed or moved to DEBUG.

## Risks / Trade-offs

- **A mark can outlive its problem.** A damaged file deleted outside strongbox keeps its mark until the next Refresh. This is the cost of having only the log, and is how strongbox 7 works.
- **"Show log" misses messages from before an addon's first install**, as its ID changes. They are still in the log.
- **Forever addons dirs.** A strict one now refuses retail-only addons from a URL, as it does from search. The message says so and names the game tracks found.
- **The file still names addons and folders.** Both are usually needed to understand a problem.
- **A user name that is also an ordinary folder name** is replaced there too.
