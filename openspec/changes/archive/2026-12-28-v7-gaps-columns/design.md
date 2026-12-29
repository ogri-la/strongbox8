# Design

## Context

- The installed tab declares every column and hides those not in `ui-selected-columns`. The setting is read once, at the start. Its order is ignored.
- Clicking a heading sorts, and Shift with a click adds a column to the sort. Nothing outside the table knows. Headings can already be dragged.
- `apply_column_layout` puts the columns in declared order each time the columns are declared, so declaring them again undoes a drag.
- Tried in the real table on 2026-12-28: `sortbycolumnlist` sorts each level of the tree and does not send the events a click sends. A row added or changed afterwards is out of place until `refreshsorting`. A sort follows its column when the column moves.
- An installed addon holds a copy of its catalogue entry. Starring changes the catalogue and not the copy, so the installed row does not change.
- Strongbox 7 upgrades a user on its first default columns to its second, on purpose. It does so each time settings are read, as it cannot tell a default from a choice. Strongbox 8 copied this, though none of its own users had the first default.
- A cell of the table can hold a Tk progress bar. Tried in the real table on 2026-12-28:
  - The bar stays with its row when the table is sorted, the row is hidden, its text, colour or tags change, and its result is replaced.
  - Twenty bars were made in 12 ms, and a bar moved 100 times in 14 ms. A bar drawn with text characters took 186 ms.
  - Its column becomes wide enough for it.
  - Clicks on it are lost unless it is given the binding tags of the table's body. With them it selects its row and opens the context menu.
- The table tells a callback which cell the pointer rests on, bars included. A tooltip made with a plain Tk window appeared and went as expected.
- GitHub gives the size of a release file before it is downloaded. Other hosts may not.
- Every change to a job queues a state update to announce it.
- Menu and heading callbacks run on the Tk thread. `SetColumnAttrs` waits for that thread, so calling it from them hangs.

## Goals / Non-Goals

**Goals:**

- What the user arranges is there next time.
- The search tab can use the same parts in section 6.

**Non-Goals:**

- A stored preset. A preset is a list of columns that is copied, as in strongbox 7.

## Decisions

### A layout is plain data, passed both ways

```
TableLayout { Columns []string; Sort []SortColumn }
SortColumn  { Column string; Descending bool }
```

`Columns` is a sequence: the titles shown, in order. The provider gives a tab its layout and its presets, and a function to call with the layout when the user changes it. The table is where the layout lives while the application runs, and is read when it is needed. There is no second copy to keep in step.

Strongbox saves it in its settings, because the columns shown are already there, and a strongbox 7 user's choice is imported into it.

Alternative: boardwalk saves layouts itself, in a file of its own. It suits other providers better. It is put off, because moving from strongbox 7 is simpler while strongbox keeps one settings file.

### Changes are found by reading the table

The table's events for sorting and moving, and the column menu, all do the same: read the layout from the table and pass it on if it differs from the last one known. Applying a layout sets the last one known first, so it is not reported.

### Columns are identified by title

Indices change when a column is dragged. Rows were written in the declared order, so after a drag an updated row had its values under the wrong headings. The tab now keeps its columns in the table's order. Strongbox maps a title to the name in its settings, which are strongbox 7's: `dirsize` for size, `tag-list` for tags and `uber-button` for status.

A column shown again is put after the nearest column before it, in the order the tab declares, that is shown.

### Sorting again after rows change

After the rows of a tab are added or changed, `refreshsorting` is called once if the table is sorted. The installed tab has at most some hundreds of rows. The search tab has 6,000 or more, and sorting those took 0.4 s in section 1, so it is only done when that tab's own rows changed. That is when the catalogue is loaded, or an addon is starred or installed.

Measured with 6,126 rows: changing a value the table is sorted by takes 0.25 s, and any other value 0.03 s. A table is not sorted again until five times as long as its last sort took has passed, so one that keeps changing does not hold up the rest.

### The column menu

Right-clicking a heading uses the binding tag the table gives its headings. The menu is built each time it opens, with Tk's own ticked items. "View > Columns" opens the same menu for the current tab, and is disabled when the tab offers no choice.

### Buttons and messages

A provider declares them, as it declares its menus:

```
Provider.Tabs() []TabParts
TabParts { Tab string; ServiceIDs []string; EmptyMessage string }
```

`StartProviders` collects them where it collects menus, so a provider that failed to start adds none. `GUIUI.AddTabParts` builds them once the providers have started, matching a tab by its title. A tab or service that does not exist is logged as a WARN and left out. Columns and presets are still given to the tab in `main.go`, where they are now.

A button is put at the right end of the search bar. Whether it is enabled is worked out after each change of state, as a menu's items are when it opens. "Update all" applies when an addon can be updated, which changes the menu item too.

The message is a label inside the table, above its column lines, while it has no rows. Beside the table it would be painted over, as the table is drawn off screen and copied. A table hidden by a search is not empty, so it does not show then.

### The selected addons dir

A tag, `TAG_CURRENT`, says a result is the one in use, and its row is drawn in bold. It is a hint like the others there, `TAG_BUSY` and `TAG_MUTED`.

### Cells that do something

A column declaration gains two optional fields:

- `ServiceIDs`: a click runs the first of these services that applies to the clicked row, and nothing when none does. The star column has Star and Unstar. Section 6 can use it for Install.
- `TooltipFn(Result) string`: the text shown when the pointer rests on a cell. Empty text shows nothing.

The arrow that expands a row is inside the first cell and does not count as it.

A click counts when the button is pressed and released in the same cell, without Shift or Control, which select rows. It acts on that row only, whatever else is selected.

The tooltip is one small window, made by a script beside the other Tk scripts. It needs no new library.

### The status column

Boardwalk owns the column and puts it together, as it knows the log and the jobs. The provider says what it knows of a result:

```
GUITab.SetStatus(func(Result) []StatusMark)
StatusMark { Symbol string; Text string }   // "⚫", "pinned to 1.2.3"
```

| from | shown | when pointed at |
|---|---|---|
| a job about the result | a progress bar | the job's name and progress |
| the log | `✖ 1` errors, `⚠ 2` warnings, or `✔` for neither | "1 error, 2 warnings", or "no problems" |
| the provider | its marks, after those | their text |

`✔`, `⚪`, `⚫` and `↦` are the symbols strongbox 7 had before it used an icon font. Its warning was a bar, `━`, which beside a number reads as a minus sign, so warnings are `⚠` and errors `✖`. Strongbox 7 hid an addon's errors when it was ignored or pinned. Here both are shown, so a problem is never hidden. `✔` is only for rows the provider has a status for, which is addons. Nothing is stored on `Result`.

It takes the place of `COLUMN_WARNINGS`, and `uber-button` in the settings now selects it. Sorting by it puts errors first, then warnings, then the rest.

### Progress

A job can be about a result: `StartItemJob(id, name)` sets `JobInfo.ItemID`, as a log message has an item ID. The status bar leaves these out, as "downloading (3/10)" already covers them.

Each addon to update or re-install gets one when the work starts. Its bar is empty while it waits, fills as its zip downloads, stays full while it waits to be installed, and goes when it is done. When the size is not known the bar moves without filling.

`DownloadFile` takes a function called with the bytes so far and the total, or 0 when it is not known. It is called as each block is read, so:

- `Job.SetProgress` announces a change only when the whole percentage changes.
- The GUI draws the bars at most once for all the changes waiting, as it does for the log.

An unchanged file is not downloaded again, so its bar goes straight to full. A repeated request is repeated before any of the file arrives, so a bar never goes back.

### Patch names

`patches.go` has strongbox 7's list as a map from a version to its name. The longest part of a version that is in the list is used, so 11.0.2 finds 11. Strongbox 7 listed 11.0.0 but not 11, so it found nothing for 11.0.2 and showed "?". It also looked up only the first of several versions. Here each version has its own line, and one with no name is left out.

The list follows the titles on the Warcraft Wiki's logo page. Strongbox 7 had 8.2 as "Eternity's End", which is 9.2. It is "Rise of Azshara". Strongbox 7's list was corrected too, and both are now the same. A new patch not in the list shows its expansion's name, so the list being old is not an error. A new expansion needs a line, as it needs one for its game track.

### Starring

`StarCatalogueAddon` and `UnstarCatalogueAddon` also change the copy held by each installed addon with the same key. The addon keeps its match. The star column is a value of `Addon`, as other columns are: `★`, `☆` for one that can be starred, so there is something to click, and blank for one with no match in the catalogue.

### Settings

`ui-sort-columns` is new and optional, so the settings version stays 1. An older strongbox 8 ignores it. The old default columns are replaced only when strongbox 7's settings are imported.

Strongbox 7 shows columns in one fixed order, whatever order its settings list them in. The import puts them in that order, so the tab looks as it did.

## Risks / Trade-offs

- **A user with a hand-edited `ui-selected-columns`** sees its order for the first time.
- **"Fat" is wider than most windows**, as in strongbox 7. The status column is last in it, and can be dragged.
- **Symbols depend on the computer's fonts.** They were drawn on Linux. Windows has not been tried. Pointing at them gives the words.
- **The status column says less at a glance than "2 warnings".** It has more to say in less room, and the words are in the tooltip.
- **This makes the section larger.** Progress is its own group of tasks, and the status column works without it.
- **Column widths are not kept.** A column fits its values each time.
