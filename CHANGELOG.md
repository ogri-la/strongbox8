# Change Log
All notable changes to this project will be documented in this file. This change log follows the conventions of [keepachangelog.com](http://keepachangelog.com/).

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## 8.0.0-alpha.7 - 2026-12-29

Brings over what strongbox 7 had and strongbox 8 did not. See `docs/v7-feature-gaps.md` for each feature, those
left out, and why.

### Added

* gui, a dark theme, chosen in "View" and kept. its colours are those of [Dracula](https://github.com/dracula/dracula-theme)
    - the `dark`, `dark-green` and `dark-orange` themes of strongbox 7 are read as `dark`
    - strongbox opens in the chosen theme
* gui, columns are chosen by right-clicking a heading or from "View > Columns" (bw)
    - the installed tab has three presets: default, skinny and fat
    - the columns, their order and the sorting are kept, for the installed and search tabs
* gui, a status column on the installed tab, in place of strongbox 7's 'uber button'
    - it shows errors, warnings, ignored, pinned and updates, and a progress bar while an addon is updated
    - pointing at it explains it, and clicking it opens "Properties"
* gui, a log tab, with a filter by level and a search (bw)
    - "Show log" on a row shows the messages about it and what is inside it
    - the status bar counts warnings and errors, and clicking the count opens the log
* gui, "Properties" shows all of the data of a row in the side panel, with buttons for its actions and links that open (bw)
    - it follows the selected row, and Esc closes it
* gui, the search tab is filtered by star, host and tag, and "Clear" removes the search and filters
    - clicking an addon's tags lists them, to search for others with one. this works from the installed tab too
* gui, addons are installed from the search tab by clicking "install" on a row, or with "Install selected"
    - addons that are installed are dimmed
* gui, a star column on the installed and search tabs, clicked to star or unstar an addon
* gui, "Update all" beside the search box of the installed tab
* gui, "Find similar" and "Unstar" for an installed addon
* gui, pointing at a WoW version shows the name of its patch, such as "The War Within: Ghosts of K'aresh"
* gui, "Fix metadata" for an addon whose `.strongbox.json` file is invalid. it removes the file so the addon can be managed again
* gui, "View > Statistics": addons for each host, starred, matched and ignored, their size, and GitHub's request limit
* gui, "File" can browse and remove the selected addons directory
* gui, a "Cache" menu to clear the HTTP cache, addon zips, catalogues and log files
* gui, F5 refreshes, Ctrl+Q quits, and Alt opens a menu by its underlined letter
* gui, messages when there is no addons directory, and when no addon is found
* `--version` prints the version
* `--debug` writes a log file that is safe to share
    - it leaves out the home directory, user name, computer name and the query part of URLs
* `NO_COLOR` is respected

### Changed

* gui, the "Catalogue" menu lists the catalogues, and the "Preferences" menu ticks preferences. they were forms
* gui, the status bar counts addons and addons directories when nothing is running, previously 'idle'
    - a newer strongbox is a link in it
* gui, "About" has links that are clicked
* gui, the selected addons directory is in bold
* gui, numbers, sizes and dates sort by value, and a sorted table stays sorted (bw)
* gui, source and updated date are shown on the search tab, and downloads have a comma between thousands
* gui, text that is disabled or muted is darker in the light theme
* strongbox, a strict addons directory refuses an addon for another game track, whether from the search tab, a URL or a zip file
    - a relaxed one installs it with a warning
    - a refusal names the game tracks the addon does have
* strongbox, updates and re-installs are downloaded together and then installed in the order of their names
* strongbox, "Refresh" asks each addon's host again, previously answers up to an hour old were used
* strongbox, an addon is matched and checked for updates once it is no longer ignored
* failed requests are tried three times (bw)
* what has not changed on its host is not downloaded again (bw)
    - when GitHub's request limit is reached the last answer is used, with a warning
* strongbox, dialogs say 'metadata' and log messages say 'nfo (metadata)', previously 'nfo'
* CI checks for known vulnerabilities weekly, previously daily

### Fixed

* gui, a row updated after a column was dragged had its values under the wrong headings (bw)
* gui, choosing an item of "Provider Services" stopped the application (bw)
* gui, a row that arrived during a search was shown whether it matched or not (bw)
* gui, the size column was always blank, and the WoW column was for an addon that does not suit the addons directory's game track
* gui, "Browse" for an addons directory only worked on Linux
* gui, "Set strictness" always started ticked, whatever the addons directory's setting
* gui, a date 28 or 29 days ago was '0 months ago' (bw)
* strongbox, starring an addon marked the others as not installed
* strongbox, starring an installed addon did not show until the next refresh
* released binaries gave their version as '8.0.0-unreleased'
* gui, tables did not change on screen after they were first shown when using Tk 8.6.11 to 8.6.13 (bw)
    - the `.AppImage` has 8.6.13. the other Linux binaries use the version installed
    - tables may flicker with these versions of Tk

## 8.0.0-alpha.6 - 2026-12-26

### Added

* `./manage.sh secaudit` checks the code for known vulnerabilities, in dependencies and in Go itself
    - CI runs it on every change and daily, and fails when it finds one. a release is refused when it finds one
* dependabot proposes updates to Go modules, the Go version releases are built with and CI actions

### Changed

* the `atk` fork is pinned to a commit in `go.work` and is no longer cloned by `./manage.sh setup`, which is removed
    - `./manage.sh update-deps` moves the pin to the latest commit on the fork's `master` branch
* `golang-set` is updated from 2.8.0 to 3.0.0
    - 2.9.0, the last version 2 release, depends on a MongoDB library. version 3 has no dependencies
* `zog` is updated from 0.21.2 to 0.24.0
* strongbox, the root of a filesystem, such as `/`, is refused as an addons dir
* a cached response is not used when a host it was redirected through is no longer allowed (bw)
* strongbox, GitHub and GitLab source IDs are compared case-insensitively, so a catalogue lists an addon once

### Removed

* strongbox, the `sourcegraph/conc` dependency. it was used once, and the standard library does the same

### Fixed

* strongbox, the reason an nfo file is refused shows the value that was refused, not its memory address

### Security

* releases are built with Go 1.26.12, previously 1.26.2
    - 25 known vulnerabilities in the standard library of 1.26.2 are in code strongbox calls, most of them denial of service
    - building strongbox needs at least 1.26.12
* the AppImage no longer looks for libraries in the directory it is started from
    - `AppRun` left an empty entry in `LD_LIBRARY_PATH`, which means the current directory
    - a file there named after a system library, such as `libX11.so.6`, was loaded and run
* the programs that build a release are fixed versions, checked against a sha256
    - previously `linuxdeploy`, `appimagetool` and the runtime inside the AppImage were whichever was latest, unchecked
* releases are built in a container without privileges
    - it was privileged, so a compromised build tool could have taken over the machine making the release

## 8.0.0-alpha.5 - 2026-12-21

### Added

* gui, table columns fill the available width (bw)
    - a column is a 'fit' column, as wide as its values, or a 'stretch' column, which takes the blank space
    - a stretch column has a minimum width, gives up width first and truncates its values
    - the last visible column stretches when no stretch column is visible
* strongbox, description stretches on the installed and search tabs, name on the files tab

### Changed

* strongbox, column widths follow the catalogue's data: name 30 characters, tags 20, versions 25 and 30
* HTTP requests are made only over HTTPS and only to known hosts (bw)
    - GitHub, GitLab, WoWInterface and the default catalogue host
    - redirects are checked the same way, at most 10 are followed, and they carry only `Accept` and `User-Agent`
    - the HTTP cache is readable only by the user
* strongbox, a catalogue location in the settings on another host is refused with a warning
* strongbox, a download, `release.json` or `.toc` URL from a host's response must be on that source's hosts
    - a GitLab `release.json` link marked external is not used
* strongbox, `GITHUB_TOKEN` is read once at startup and sent only to `api.github.com`
* strongbox, source IDs follow a grammar per host, checked wherever they are read
    - GitHub `owner/repo`, GitLab two or three path segments, WoWInterface a number
    - no request is made for an addon whose source ID fails
* strongbox, URLs from catalogues, `.toc` files, settings and the user lose their query and fragment
    - `http://` on a known host is read as `https://`, any other `http://` URL is refused
    - user information, ports and IP addresses are refused
* strongbox, catalogue entries are checked field by field, the user catalogue too
    - an entry whose URL names another addon or another host is discarded
    - a user catalogue that lost entries is copied before it is next written
* strongbox, nfo files are read with the rules used to write them
    - an addon whose nfo file is invalid is ignored, with the reason, instead of losing its ignore and pin flags
    - an addon installed from CurseForge or Tukui is ignored, with the reason
    - such an nfo file is written as grouping data only when next changed
* strongbox, `.toc` files are read as UTF-8, invalid bytes become `�`
* strongbox, an addons directory added from the GUI must be an absolute path
* strongbox, an addons directory whose name is not valid UTF-8 is skipped with a warning
* every download has a size limit, counted as it arrives (bw)
    - a download over its limit fails, leaves no file and is not cached
* strongbox, addon downloads are limited to 50 MiB, catalogues to 32 MiB, host responses to 16 MiB, `release.json` and `.toc` files to 1 MiB
    - an addon over 50 MiB is not installed, and the user is told it is larger than strongbox allows
* strongbox, addon zips are refused when they:
    - declare more than 1 GiB unpacked, or hold more than 50,000 entries
    - have a path deeper than 32 directories, or a name longer than 255 bytes
    - have a name that is not valid UTF-8, or holds a control character or any of `<>:"|?*`
    - have a name Windows reserves, such as `con.lua`, or a name ending in a dot or a space
    - have two paths that differ only by case
* strongbox, extracted files have mode `0o644` and directories `0o755`, whatever the zip records
* strongbox, extraction never follows a symbolic link in the addons directory
    - an install that would write through a symbolic link, or over something that is not a file, is refused, and nothing is removed
    - an extracted file replaces an existing file, so a hard link to a file elsewhere is not written through
    - a downloaded zip whose install is refused is deleted
* strongbox, an update whose version is too long for nfo data is refused before the installed version is removed
* strongbox, an install over an addon whose nfo file is invalid is refused, even from a zip, so the file is kept
* strongbox, a user catalogue that held CurseForge or Tukui entries is copied before it is next written
* strongbox, nfo keys are compared exactly and may appear once
* `./manage.sh setup` clones `atk` when it is missing

### Removed

* gui, the theme editor is left out of release builds (bw)
    - `./manage.sh build` includes it; a plain `go build` needs `-tags themeeditor`
    - Tcl test scripts are no longer embedded or installed into the data directory

### Fixed

* gui, text from catalogues, `.toc` files and filenames can no longer run Tcl commands (bw)
    - every value placed in a Tcl script is escaped
    - text that is not valid UTF-8 shows a replacement character and no longer stops the GUI
* gui, a column declared hidden is hidden from the start, and can be shown again (bw)
* gui, a row's expand control is in the first visible column (bw)
* gui, right-sizing a column with a fixed width and a maximum width no longer fails and leaves a busy cursor (bw)
    - a Tcl error no longer leaves a table's busy cursor on
* gui, the GUI no longer crashes at random on start-up (bw)
* updating a result no longer changes earlier copies of the application state (bw)
* strongbox, matching addons against the catalogue no longer overwrites update checks running at the same time
* strongbox, stars added while the user catalogue refreshes are no longer lost
* strongbox, an updated addon keeps its catalogue match
* strongbox, a failed reload after an update no longer leaves the addon marked busy
* strongbox, game track guessing matches `wotlk` and `tbc` as whole words only
* strongbox, addons directory paths in the settings are stored in a normalised form
* strongbox, a `release.json` response with an HTTP error status is no longer parsed

## 8.0.0-alpha.4 - 2026-11-14

### Added

* strongbox, parity with strongbox 7 for core addon management
    - addons dirs, installing from the catalogue, a URL or a zip file, updates and re-installs
    - pinning, ignoring, switching source, uninstalling, catalogue switching and the user catalogue
* strongbox, search tab matches name (exact) or description (substring), case-insensitive
* strongbox, `sbinspect` prints how an addons dir or settings file is read, without writing to it
* gui, per-tab search filter callback `(input, row) -> bool` (bw)
    - search entry is disabled on tabs without a filter
* gui, context menus offer only the services that apply to the selected rows (bw)
* gui, services can ask for confirmation before they run, such as uninstall (bw)
* gui, background jobs report progress in a new status bar (bw)
* gui, 'files' tab and File > 'Browse Directory' browse the filesystem one directory at a time (bw)
* gui, lazy rows such as directories load their children when expanded (bw)
* release building now happens concurrently

### Changed

* settings and data are kept in `strongbox8` directories, separate from strongbox 7
    - strongbox 7 settings and user catalogue are imported once, read-only
* gui, expanding, collapsing and searching rows appear on screen in one step, without flicker (bw)
    - Linux only, the binaries now need `libXcomposite`, `libXdamage` and `libXfixes`, see README
    - `BW_OFFSCREEN=0` disables it
* gui, searching no longer blocks typing on tables with thousands of rows (bw)
* gui, a column resize moves a guide line and resizes once on release (bw)
* gui, expanding a row or searching no longer changes column widths (bw)
* `./manage.sh release` refuses to run unless `./` and `./atk` are on `master` and match `origin/master`
* cleaned up release process and consolidated the disparate scripts
  - process: ./manage.sh build.image && ./manage.sh release
* tests run with the race detector and drive the GUI through whole workflows under Xvfb
* parade theme, disabled TEntry now visually distinct (grey field + foreground)
* TODO.md consolidates outstanding TODOs throughout code
  - converted it to a structured format
* ISSUES.md records known defects
* screenshots follow the strongbox 7 naming scheme

### Fixed

* game track classification no longer assumes retail
    - interface versions such as `110002` and `40400` map to the right game track
    - a Github release asset with no recognisable game track is excluded
* installing over an ignored or pinned addon is refused
* catalogue addons installed in the selected addons dir are marked installed in the search tab
* installing from a URL adds the addon to the user catalogue only after the install succeeds
* colour escape codes are removed from `.toc` labels and names
* a service that panics is reported as failed instead of successful (bw)
* a Tcl error at idle time is logged instead of opening a modal error dialog (bw)

### Removed

* `Provider.ItemHandlerMap`, replaced by services declaring the items they accept (bw)

## 8.0.0-alpha.3 - 2026-04-19

### Added

* gui, double-click to expand/collapse tree rows
* gui, right-click context menu with Properties item on all rows
    - right-click preserves multi-row selection
* gui, standard desktop keybindings for text inputs (Ctrl+A, Ctrl+Backspace, Ctrl+Delete)
* gui, app-level 'action' dispatch using an observer pattern
    - so services that don't have access to the UI can affect it (like switching tabs)
* strongbox, installing from search tab now switches to 'installed' tab first
	- so you can watch the addon appear immediately and be installed :)

### Changed

* replaced listener/event/channel system with observer pattern
* removed CLI and UI abstraction interfaces
* menus now styled by theme (background, active highlight, padding)
* service functions now execute off the Tk thread
* upgraded to Go 1.26
* `go fix` and `go mod tidy` added to lint command
* removed custom `Contains` in favour of `slices.Contains`
* observers now receive `Snapshot` type with built-in lookup instead of raw result slices

### Fixed

* false expand arrows on leaf nodes in tree view
* GUI startup visual jumping and slow display
* race condition in observer pattern state lookups
* right-click now selects the clicked row
* right-click menu no longer disappears on quick clicks

## 8.0.0-alpha.2 - 2025-09-07

### Added

* tighter integration with file menu 
    - and menu separators!
* gui error handler now prints a helpful stacktrace
* addons dir rows now have a 'selected' column with 'true' if the addons dir is selected
    - it's a bit rough but Strongbox 7 only displayed a single selected addons dir at once so didn't have this problem
* combined 'installed' and 'available' version column

### Changed

* abstract UI logic moved from 'ui' module to 'core' module
    - partly to resolve cyclic dependencies
* default tab on starting is now the addons dirs tab and not the search tab
* new addons dirs are immediately selected
* 'created' and 'updated' columns are now formatted in a human friendly relative offset

### Fixed

* fixed bug where settings weren't being saved if intermediate dirs didn't exist
* fixed bug where forms would accumulate in the side panel
* fixed bug where updates to child items with no direct descendent of the root item were ignored
* fixed issue where settings may be altered because of migrations during their load, but not saved afterwards
* fixed missing values in 'tags' columns

### Removed

## 8.0.0-alpha.1 - 2025-08-24

### Added

* initial release of Strongbox 8.0.0

### Changed

* application implementation changed from Clojure to Go, GUI changed from JavaFX to Tcl/Tk
