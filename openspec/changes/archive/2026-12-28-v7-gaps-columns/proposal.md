# Proposal

## Why

The installed tab's columns can only be changed by editing the settings file, and sorting is forgotten when strongbox closes. The tab also does not show which addons dir is selected, or offer "Update all" where the updates are. This is section 5 of `docs/v7-feature-gaps.md`.

## What Changes

- **Columns are chosen in the GUI (1b, 2b).** Right-clicking a column heading, or "View > Columns", opens a menu of three presets (Default, Skinny, Fat) and every column with a tick. A preset sets the columns, which the user then changes. Dragging a heading keeps its new place.
- **Sorting is saved**, by several columns when the user sorts by several. "No sorting" returns to the usual order.
- **A sorted table stays sorted.** Today a row that arrives or changes after sorting is out of order until the user sorts again.
- **"Update all" button (1f)** beside the search box of the installed tab. Strongbox declares it, as it declares its menus, and boardwalk places it. It is disabled when nothing has an update, as is the menu item.
- **The selected addons dir is in bold (2f).**
- **A status column (15f)** in place of the warnings column, as strongbox 7's "uber button" was. It shows whether an addon is healthy, ignored, pinned or has an update, and a progress bar while it downloads. Clicking it opens Properties.
- **Patch names (12f).** Pointing at a WoW version shows its name, such as "The War Within".
- **A star column (5f)** that is clicked to star or unstar, and "Unstar" for an installed addon (19f). Starring one now shows at once. Today nothing changes until the next refresh.
- **"Find similar" (18f)** opens the search tab with the addon's name in the search box.
- **A welcome message (22f)** when there is no addons dir, saying how to add one.

## Capabilities

### New Capabilities

- `bw/table-layout`: which columns a table shows, in what order and how it is sorted, chosen by the user and kept by the provider.
- `bw/tab-toolbar`: buttons and messages a provider declares for a tab.
- `bw/table-cells`: cells that can be clicked, that explain themselves when pointed at, and that show a row's status and progress.

### Modified Capabilities

- `bw/table-sorting`: a table stays sorted.
- `bw/log`: the counts are shown in the status column.
- `bw/background-jobs`: a job can be about one result.
- `strongbox/gui`: the installed tab's columns, presets, button, bold row, status, patch names, star, "Unstar", "Find similar" and the welcome message.
- `strongbox/settings`: the order of `ui-selected-columns`, and the new `ui-sort-columns`.
- `strongbox/user-catalogue`: starring shows on installed addons.

## Impact

- `bw/ui`: the column menu, applying and reporting a layout, sorting after rows change, buttons beside the search box, and a message over an empty table.
- `bw/core`: an action that searches a tab, a tag for the item in use, and the result a job is about. The `Provider` interface gains a method, and `IDownloader.DownloadFile` gains a progress callback.
- `bw/http_utils`: reports the bytes downloaded.
- `strongbox/main.go` and `strongbox/src`: `settings.go`, `provider.go`, `catalogue.go`, `addon.go`, `install.go`, `update.go`, and a new `patches.go`.
- `Result` and `ItemInfo` do not change. No new dependencies.

## Non-goals

- Choosing columns, clicking a star and showing progress in the search tab. That is section 6, and uses what this adds.
- Saving the width of a column.
- Settings kept by boardwalk. Strongbox keeps its settings file for now, which keeps the move from strongbox 7 simple.
- A progress bar while an addon is checked for updates. A check is one or a few short requests. The row is blue meanwhile, as now.
- "Source" and "Releases" as submenus (20f). A long-lived addon has over a hundred releases.
- Highlighting the row under the pointer (5d).
- The changelog. It is updated once all the sections are done.
