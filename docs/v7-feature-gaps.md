# Features in strongbox 7 missing from strongbox 8

Compared 2026-12-26: strongbox 7.8.1 against strongbox 8 at commit `053e76d`, a local build.

The source of both was compared, then both were run under Xvfb with throwaway settings and addons.

- **[P]**: already recorded as not carried over by the change `2026-10-11-strongbox7-parity`.
- **[S]**: read in the source, not seen running.

Item numbers are stable. Do not renumber them, refer to them.

## Decisions

Made 2026-12-27. The changelog is updated from this section in one go, once the work is done.

### Left out

| Items | Decision | Why |
|---|---|---|
| 1j | No strongbox options on the command line, including `--addons-dir` | The CLI is gone. strongbox is a provider within a larger application, and its options do not belong to that application. |
| 4j | `ERROR` is the highest log level | A fatal problem is a crash, which always prints to the terminal. |
| 8i, 9i | No paging and no random sample of search results | v8 is fast enough to list the whole catalogue. |
| 21f | An addon without nfo data cannot be pinned | v7 offered it, but it never worked. It does not create nfo data in order to pin: the pin alone is not valid nfo data, so v7 logs an error and writes nothing. |
| 2c | No menu items to delete `WowMatrix.dat`, `.wowman.json` or `.strongbox.json` files | They are old utility helpers whose time has passed. |
| 1k | No built-in catalogue. When a download fails the existing copy is used | It would only help an installation that has never been online, which is very rare. A copy inside strongbox also has to be kept current. |
| 4a | No "Re-install all" | Probably rarely used, unsafe and buggy. Reconsidered if someone asks for it. |
| 1l | Packaging is not part of this work | Releases are built from a separate repository. |

### Changed from v7

| Items | Decision |
|---|---|
| g, 5b, 8g | The addon detail tab is replaced by "Properties", shown in the side panel. It shows the raw data of the selected _item_ in the same way for every type of data: an addon, one of its directories, a `.toc` file, a log message and so on. It is the item's own JSON, as names and values. It belongs to the application, and a provider does nothing to get it. |
| 1g, 4g, 5g, 6g | In the raw data: versions, description, grouped directories, and every addon sharing a directory. "Copy as JSON" replaces the JSON and text views. |
| 2g, 3g, 3f | Properties has a button for each action enabled in the row's context menu. "Releases" opens a form, there is no install button beside each release. Game track and strictness are two buttons on an addons dir. |
| 6f, 7f, 10f | A web address in the data opens the browser, and a local file opens its directory. An addon lists its web page at each of its sources. |
| 7g | The log messages about an item are not in Properties, "Show log" lists them. |
| 17f | Double-click still expands a row. |
| 3b | Two themes, light and dark. Existing preferences are migrated: `dark-green` and `dark-orange` become `dark`. |
| 1b, 2b | Columns can be shown and hidden, starting from a preset that the user then customises. The sort order is saved too, including sorting by several columns. |

### Separate work

| Items | Decision |
|---|---|
| 1a, 2a, 3a | Importing and exporting lists is a good idea, but v7's is buggy. It is a large piece of work, done separately. |

### Game tracks and addons dirs

| Items | Decision | Why |
|---|---|---|
| 14f | An unusable interface version, such as `00000`, is invalid. The WoW column stays blank, no default is shown. | `00000` was seen once while building the catalogue, meant as "all versions". It is undocumented and rare, and v8 is strict. |
| 2f | v8 keeps a selected addons dir. How it is used is revisited in v9. | Installing needs one target, and strongbox avoids asking the user to decide. It takes the safest path and warns. |
| 3f | Strictness stays. A new addons dir is strict and the user can relax it. | Forever has more in common with retail than with the classics. About half of the short catalogue, 3,034 of 6,126 addons, lists retail but not Forever. |

### Downloads

| Items | Decision |
|---|---|
| 3k | ETag caching returns, in boardwalk. Downloading is boardwalk's job: strongbox asks for a download and gives its parameters, such as headers. GitHub, its file host and GitLab send ETags, WoWInterface's API does not. An unchanged response from GitHub's API does not use up the quota, but only when `GITHUB_TOKEN` is set. Users without a token have the tightest limit, 60 requests an hour, and ETags do not ease it: a check of one confirmed that an unchanged response is still counted. When the limit is reached, the last stored answer is used, whatever its age, with a warning. |
| 6b | View > Refresh asks each addon's host again. v7 deleted the cache first. v8 only expires it, so an unchanged answer is not downloaded again. Each Refresh is one request per addon. |
| 1c | A Cache menu clears the HTTP cache, the selected addons dir's zips, the catalogues, or all three, without asking to confirm, as in v7. Clearing log files was added with the log. |
| 2k | Three attempts on server and connection errors, one second then two apart. This covers every download. v7 did it for API requests only. Having no network still fails at once. |
| 3k | Stored answers are kept for 30 days, and still used for an hour without asking. |
| 4k | Updates download in parallel and install one at a time, ordered by name. Re-installs do the same. v7 installed in parallel, first come first served, behind locks on the directories each addon needed. A fixed order gives the same result every time and allows for an installation plan. |

### The log

| Items | Decision |
|---|---|
| h, 7g | The log returns to the GUI, as in v7: it is a list of messages, each with optional metadata such as the ID of the item it is about. An item's messages are found by ID, and nothing is stored on the item. |
| 1h, 7g | A log tab with a level filter and search. "Show log" on any row's context menu opens it with only the messages about that row and those below it. |
| 8f, 16f | A column counts the warnings and errors about a row and those below it. Counts restart on Refresh, and for one addon when it is checked or changed. v7 only restarted them on refresh. It became the status column, see below. |
| 2h | No split log pane. The status bar shows the number of warnings and errors, and clicking it opens the log tab. |
| 5h | No dialog of warnings after installing from a file. They are messages about the installed addon. |
| 5k | An addon is warned about when its update is for another game track. |
| 6k | Not needed. In v8 an addon's updates always come from the host it was installed from. |
| 3j | `--debug` writes a log file safe to share in a public issue tracker. It names the release, operating system, desktop session and Go version. The home directory, user name, computer name and URL query strings are left out. Addon and folder names stay. |
| 1c | "Clear log files" is in the Cache menu, and part of "Clear all". |
| | What each message is logged at was reviewed, as WARN is now something the user sees. |

### Columns and the installed tab

| Items | Decision |
|---|---|
| 1b, 2b | Columns are chosen from a menu, by right-clicking a heading or in "View > Columns": three presets, then each column with a tick. The order and sorting are kept in the settings. Column widths are not. |
| | Strongbox keeps its own settings file, which keeps the move from strongbox 7 simple. Boardwalk settings are left until later. |
| | Strongbox 7's first default columns become the newer default when its settings are imported, as in v7. v7 did this at every start. v8 does it once. |
| 1f | "Update all" is beside the search box. Providers declare such buttons and boardwalk places them. It is disabled when there is nothing to update. |
| 2f | The selected addons dir is in bold. |
| 5f, 19f | A star is clicked to star or unstar an installed addon, or it is done from the context menu or Properties. |
| 12f | Pointing at a WoW version shows the name of its patch. v7 showed "?" for Dragonflight, The War Within and Midnight patches without a name, and had the wrong name for 8.2. v7's list was corrected too. |
| 15f, 16f | A status column does what v7's "uber button" did. It shows problems, ignored, pinned, an update, and a progress bar while an addon downloads. Clicking it opens Properties. Unlike v7, being ignored or pinned does not hide a problem. There is no progress bar for a check for updates, which is a few short requests. |
| 18f | "Find similar" opens the search tab with the addon's name. |
| 20f | "Source" and "Releases" stay forms. One addon had 105 releases, too many for a submenu. |
| 22f | A welcome message says how to add an addons dir. There is no message for no columns, as the last one cannot be hidden. |
| 5d | Left out: highlighting the row under the pointer. |
| | A bug found on the way: after dragging a column, an updated row showed its values under the wrong headings. |

### Search tab

| Items | Decision |
|---|---|
| 3i, 4i, 5i | Filters beside the search box: starred only, host, and tags with "any of" or "all of". A provider names the columns, boardwalk does the rest. |
| 5i, 11f | A tag is chosen by clicking an addon's tags, which lists them. v7 had a button for each tag in each row. It works from the installed tab too. There is no list of every tag, as v7 had none and the short catalogue has 88. |
| 1i, 12i | An "install" column is clicked to install, and says "installed" for those that are, which are dimmed. "Install selected" shows how many. Both go to the installed tab, as in v7. |
| 7i | Source and updated date are shown. The columns are chosen and kept as in the installed tab. |
| 10i | Downloads have a comma between thousands. v7 followed the computer's language. |
| 6i, 13i | "Clear" removes the search and filters. "No addons found" is shown when nothing matches. |
| | Bugs found on the way: an addon that arrived during a search was shown whether it matched or not, and starring one addon marked all the others as not installed. |

### Menus, shortcuts and the status bar

| Items | Decision |
|---|---|
| 1d, 2d, 3d | Only F5, Ctrl+Q and Ctrl+F. Esc closes the side panel. v7's Ctrl+N, B, U, I, H, L and W are left out: a menu, a tab or a button does each. |
| 4d | Alt opens a menu by its underlined letter. |
| | Menus stay the same while strongbox runs. Only ticks and disabled items change. What cannot be used is greyed out, not hidden. |
| 4b, 5a | "View" lists the tabs. "File" has browsing and removing the selected addons dir. |
| 1e, 2e | The catalogues are in their menu, the one in use ticked. Two preferences are ticks. The number of zips to keep is a form, as v8 can keep any number and v7 only none or all. |
| 3e | "About" is a window of our own, so its links can be clicked. |
| 4h | The status bar counts addons and addon dirs when nothing is running. |
| 3h | Statistics open in Properties, from "View" or by clicking that count. |
| 4f | A newer strongbox is a link in the status bar. |
| | A bug found on the way: choosing anything in "Provider Services" stopped the application. |

### Themes

| Items | Decision |
|---|---|
| 3b | Light and dark, chosen in "View" and kept. The dark one is [Dracula](https://github.com/dracula/dracula-theme). v7's light stays light, and its dark, dark-green and dark-orange become dark. |
| | Every colour is in one table for each theme. A test checks that text can be read in both. |
| | Strongbox opens in the chosen theme. The desktop's own setting is not followed, as there is no one way to ask for it. |

### Invalid nfo files

An addon whose nfo file is invalid is ignored and could not be changed until the user deleted the file by hand. "Fix metadata" is done, and closed the TODO "Delete corrupt NFO data on read failure" and X5 in `docs/security-review.md`.

- The addon's context menu gets "Fix metadata", for one or several addons. It is offered only when the nfo file is invalid, and deletes that file.
- Menus and dialogs say "metadata", not "nfo": users do not know what an nfo file is. This includes the existing dialog errors that mention nfo files.
- Log messages the user will see say "nfo (metadata)", for example "ignoring addon, its nfo (metadata) file is invalid".
- strongbox never deletes the file by itself: that would silently remove a pin or an ignore flag.
- No `.invalid` copy is left in the addon's directory. Users already dislike strongbox writing `.strongbox.json` files there. Storing that state centrally may be looked at in v9.
- Afterwards the addon is treated as one strongbox did not install.

## Installing for a mismatched game track

Decided: the same rule applies wherever an addon comes from. A strict addons dir refuses, a relaxed one takes the nearest game track and warns.

| Install from | Addons dir | v7 | v8 now | Decided |
|---|---|---|---|---|
| search | strict | refused, with a warning in the log | refused, with a dialog | refused. The dialog also names the game tracks the addon does have |
| search | relaxed | installs the nearest game track, warns only when it later finds an update | installs the nearest game track, no warning | installs it, with a warning |
| URL | strict | nothing installed | installs the nearest game track, no warning | refused, as from search |
| URL | relaxed | installs the nearest game track | installs the nearest game track, no warning | installs it, with a warning |
| zip file | strict | installed, not checked | installed, not checked | refused when no `.toc` suits the addons dir, or none names a known game track |
| zip file | relaxed | installed, not checked | installed, not checked | installed, with a warning when no `.toc` suits the addons dir |

v7 7.5.0 changed how zip files install (its issue #433), but only for ignored and pinned addons: a zip file installs over an ignored addon, and removes a pin. v8 does the same, and that stays. Nothing was found that decided to skip the game track check.

## Sections of work

Agreed, in order. Each is one OpenSpec change on this branch.

| # | Section | Items |
|---|---|---|
| 1 | Small fixes (done) | 9f, 13f, 11i, 7k, 2j, 5j, "Fix metadata" |
| 2 | Downloads and cache, mostly boardwalk (done) | 6b, 1c, 2k, 3k, 4k |
| 3 | The log: a log tab, and messages that say which item they are about (done) | 1h, 2h, 5h, 7g, 8f, 16f, 5k, 6k, 3j, mismatched game tracks |
| 4 | Properties (done) | 1g to 6g, 17f, 6f, 7f, 10f, 3f |
| 5 | Columns and the installed tab (done) | 1b, 2b, 1f, 2f (show which addons dir is selected), 5f, 12f, 15f, 18f, 19f, 20f, 22f, 5d |
| 6 | Search tab (done) | 1i to 7i, 10i, 12i, 13i, 11f |
| 7 | Menus, shortcuts and status bar (done) | 4b, 5a, 1d to 4d, 1e to 3e, 4f, 3h, 4h |
| 8 | Themes (done) | 3b |

## To polish

Noticed while working, and left until the sections are done.

- The status column is off the right edge with the default columns and window size, so warnings and progress can be missed.
- Versions sort as text: 11.2.8 comes before 2.0.
- The symbols for ignored and pinned addons are not clear (in `TODO.md`).
- The symbols of the status column have not been seen on Windows.
- Properties leaves out the buttons of what cannot be done to an item. They should be greyed out.
- Statistics open with every group shut.
- In the dark theme a light line, one pixel high, is above the headings of a table.
- The menu bar may stay light in the dark theme on Windows, which draws it itself.
- Tables may flicker in the `.AppImage`: its Tk, 8.6.13, cannot paint off screen. Tk 8.6.14 and later can.
- No test checks what is on the screen, so tables that stopped changing in the `.AppImage` went unnoticed.
- CI does not have `xdotool`, so the tests that use the pointer are skipped there.

## a. File menu

- **1a.** Import a list of addons [P]
- **2a.** Export a list of addons [P]
- **3a.** Export the user-catalogue
- **4a.** Re-install all. In v7 this only acts on the selected addons, which looks like a v7 bug [S].
- **5a.** Browse and remove the current addon directory from the menu. v8 only has these on the directory's right-click menu. Its "Browse Directory" item is a different feature.

## b. View menu

- **1b.** Turn individual columns on and off. v8 reads the setting `ui-selected-columns`, but it can only be changed by editing the settings file.
- **2b.** Column presets: default, skinny, fat [P][S]
- **3b.** Themes: light, dark, dark green, dark orange [P]
- **4b.** Menu items for switching tabs
- **5b.** List of open addon detail tabs, with "Close all" [S]
- **6b.** (done) A refresh that clears the HTTP cache first. v8's Refresh can reuse API responses up to an hour old [S].

## c. Cache menu

The whole menu is missing [P].

- **1c.** (done) Clear the HTTP cache, addon zips, catalogues, log files, or all of them
- **2c.** Delete `WowMatrix.dat`, `.wowman.json` and `.strongbox.json` files

## d. Keyboard and mouse

No keys were tested, there was no window manager.

- **1d.** Ctrl+N, Ctrl+B, Ctrl+U and Ctrl+Q: new addon directory, browse, update all, exit
- **2d.** F5 to refresh
- **3d.** Ctrl+I, Ctrl+H and Ctrl+L for the installed, search and log tabs, and Ctrl+W to close a detail tab [S]
- **4d.** Alt shortcuts for the menus [S]
- **5d.** Row highlight under the pointer

## e. Other menus

- **1e.** The Catalogue menu ticks the current catalogue and switches in one click. v8 opens a form.
- **2e.** Preferences are direct tick items. v8 uses one form, which also sets how many zips to keep.
- **3e.** Clickable project link in About

## f. Installed tab

Toolbar:

- **1f.** "Update all" button
- **2f.** Addon directory dropdown
- **3f.** (done, in Properties) Game track dropdown and "Strict" checkbox. v8 uses right-click forms.
- **4f.** "Update Available" button when a newer strongbox exists [S]

Columns:

- **5f.** Star button [S]
- **6f.** (done) "Browse local files" link [S]
- **7f.** (done) Links to the addon's other sources [S]
- **8f.** (done) Status column: tick, warning, error, ignored, pinned, update available
- **9f.** (done) Size. v8 has the column, but `Addon.Size` is never set, so it is always blank.
- **10f.** (done) Clickable source link
- **11f.** Clickable tags that filter the search [S]
- **12f.** Patch name tooltip on the WoW version, for example "Dragonflight" [S]
- **13f.** (done) WoW version for an addon that does not suit the directory's game track. A classic addon in a strict retail directory showed `1.15.7` in v7 and blank in v8.
- **14f.** A default WoW version when the `.toc` has none [S]

Rows and right-click menu:

- **15f.** Progress bar per addon [S]
- **16f.** (done) Warning and error marks per addon
- **17f.** (left as it is, see Properties) Double-click to open addon details
- **18f.** "Find similar"
- **19f.** Unstar. v8 can star an installed addon, but only unstar it from the search tab [S].
- **20f.** "Source" and "Releases" as submenus. v8 uses forms.
- **21f.** Pinning an addon strongbox did not install. v7 offers it but fails, v8 does not offer it.
- **22f.** Messages for an empty state: welcome screen, "No addons found", "No columns selected" [S]

## g. Addon detail tab

The whole tab is missing [P].

- **1g.** (done) Title, versions, description, and links to local files and the host
- **2g.** (done) Buttons: install or re-install, update, pin, ignore, delete
- **3g.** (done, as a form) Release list with an install button per release
- **4g.** (done) Grouped addons
- **5g.** (done) Mutual dependencies [S]
- **6g.** (done) Raw data view [S]
- **7g.** (done) That addon's own log messages, with a level filter
- **8g.** Several tabs open at once, for installed or catalogue addons [S]

## h. Log and status

- **1h.** (done) Log tab with level filter, counts and coloured rows [P]
- **2h.** (replaced by the status bar count) Split log pane, opened from a "warnings (n)" or "error (n)" button [P]
- **3h.** "More stats" pane: totals per host, starred, GitHub request quota
- **4h.** Status text: addons in catalogue, installed, matched. v8 shows only running jobs or "idle".
- **5h.** (replaced by the log) Dialog listing warnings raised while installing from a file. v8 reports failures, but messages such as "will also install these addons" only go to the terminal [S].

## i. Search tab

- **1i.** "Install selected" button, and an install button per row
- **2i.** Star column. v8 can star an addon, but nothing shows that it is starred.
- **3i.** Filter to starred addons [P]
- **4i.** Filter by host [P]
- **5i.** Filter by tag, any of or all of [P][S]
- **6i.** "Clear" button
- **7i.** Source and updated columns. v8 hides both, with no way to show them.
- **8i.** Previous and next paging
- **9i.** Random sample of results
- **10i.** Thousands separators in downloads
- **11i.** (done) Correct sorting by downloads. v8 sorts them as text: 11816, 14090, 21802, 23, 2824.
- **12i.** Installed addons dimmed. v8 has an "installed" column instead.
- **13i.** "No search results" message [S]

## j. Command line

- **1j.** `--addons-dir`, `--headless`, `--ui`, `--action` and `--[no-]update-check` [P]
- **2j.** (done) `--version`
- **3j.** (done) `--debug`, which also writes a log file
- **4j.** `fatal` verbosity level
- **5j.** (done) `NO_COLOR` support. v8 still prints colours.

## k. Behaviour

All of these are [S].

- **1k.** Built-in emergency catalogue when the download fails
- **2k.** (done) Three attempts on server and connection errors. v8 tries once.
- **3k.** (done) ETag caching, so unchanged files are not downloaded again
- **4k.** (done, downloads only) Parallel installs and updates. v8's "Update all" goes one at a time. Concurrent installs within an addons dir were a non-goal of the parity change [P].
- **5k.** (done) Warning when an update is for a different game track
- **6k.** (cannot happen in v8) Warning when an update comes from a different host
- **7k.** (done) Matching and update check after "Stop ignoring". v8 only reloads from disk, so updates may not show until a refresh.

## l. Packaging

- **1l.** AUR, Flatpak, `.jar` and macOS. v8 adds Windows and arm64.

## m. Recent v7 releases

Nothing here is missing from v8.

| Version | Change | In v8 |
|---|---|---|
| 7.8.1 | `_forever_` paths default to Forever | yes [S] |
| 7.8.1 | Import of Forever-only addons | yes [S] |
| 7.8.1 | Addons with several unsuitable `.toc` files stay visible | yes [S] |
| 7.8.0 | Forever support | yes [S] |
| 7.8.0 | Two-digit interface versions | yes |
| 7.7.0 | Midnight | yes |
| 7.7.0 | Pre-releases ignored in the update check | yes [S], see 1n |

## n. Other problems found

- **1n.** v8's check for a newer strongbox looks at v7's repository, `ogri-la/strongbox`. v8 is released from `ogri-la/strongbox8`, so its users are not told about new v8 releases [S]. Left as it is: v8 is merged into `ogri-la/strongbox` once it is stable, and the alphas are not meant for general use.
- **2n.** In v7 with a fresh profile, starring an addon failed on both attempts. The log said "catalogue data is invalid, refusing to write" and no `user-catalogue.json` was written. The cause was not traced.

## Deliberate differences

Not counted as gaps:

- v8 is stricter about guessing game tracks and about which zips it accepts.
- v8 keeps missing addon directories in the settings.
- v8 reports invalid `.strongbox.json` files instead of deleting them.
