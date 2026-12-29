# strongbox/gui Specification

## Purpose

Defines how strongbox's features are reached through boardwalk's GUI: tabs, menus, context menus and forms, so every core workflow can be done with the mouse and keyboard and driven by integration tests.

## Requirements

### Requirement: Tabs

Strongbox SHALL present an "installed" tab listing addons dirs with the selected addons dir's addons as its children, a "search" tab listing catalogue addons, and a "log" tab last. The installed tab SHALL be shown first.

#### Scenario: Start

- **WHEN** strongbox starts with a selected addons dir holding two addons
- **THEN** the installed tab is shown with the addons dir expanded to its two addons

### Requirement: Menus

Strongbox SHALL contribute these menu items:

| menu | item | key | effect |
|---|---|---|---|
| File | Install addon from file | | choose zip files and install them |
| File | Import addon | | enter a URL and install it |
| File | New addons directory | | choose a directory and add it |
| File | Browse addons directory | | open the selected addons dir in the desktop's file manager |
| File | Remove addons directory | | remove the selected addons dir from strongbox, as its context menu does |
| File | Update all | | update all updateable addons |
| View | Refresh | F5 | refresh the selected addons dir and catalogue, asking each addon's host again |
| View | Statistics | | show statistics |
| Catalogue | each catalogue location | | switch to it. The current one is ticked |
| Catalogue | Refresh user catalogue | | refresh the user catalogue |
| Cache | Clear HTTP cache | | delete stored HTTP responses |
| Cache | Clear addon zips | | delete the selected addons dir's downloaded zips |
| Cache | Clear catalogues | | delete downloaded catalogues |
| Cache | Clear log files | | delete log files, except the one being written |
| Cache | Clear all | | do all four |
| Preferences | Keep user catalogue updated | | turn `keep-user-catalogue-updated` on or off. Ticked when on |
| Preferences | Check for a newer strongbox at startup | | turn `check-for-update` on or off. Ticked when on |
| Preferences | Addon zips to keep | | edit `addon-zips-to-keep` |

A menu item SHALL NOT exist without an implementation. Items that need an available addons dir SHALL be disabled when there is none.

#### Scenario: No placeholders

- **WHEN** any strongbox menu item is chosen
- **THEN** it performs its effect and does not log "not implemented"

#### Scenario: No addons dir

- **WHEN** no available addons dir exists
- **THEN** "Install addon from file", "Import addon", "Browse addons directory", "Update all" and "Clear addon zips" are disabled

#### Scenario: Clear all without an addons dir

- **WHEN** no available addons dir exists and the user chooses "Clear all"
- **THEN** the HTTP cache, the catalogues and the log files are cleared

#### Scenario: Switch catalogue

- **WHEN** the user chooses "Full" in the "Catalogue" menu
- **THEN** the full catalogue is loaded, and "Full" is ticked the next time the menu opens

#### Scenario: Turn a preference off

- **WHEN** "Check for a newer strongbox at startup" is ticked and the user chooses it
- **THEN** `check-for-update` is saved as false

### Requirement: Context menus

Right-clicking selected rows SHALL offer the services applicable to the selection, disabled when not applicable:

| selection | services |
|---|---|
| one addons dir | Select, Set game track, Set strictness, Browse, Remove |
| one or more addons | Check for updates, Update, Re-install, Pin, Unpin, Ignore, Stop ignoring, Fix metadata, Star, Unstar, Uninstall |
| exactly one addon | additionally Releases, Switch source, Find similar |
| one or more catalogue addons | Install, Star, Unstar |

Update SHALL be enabled only when a selected addon is updateable. Pin, Releases and Switch source SHALL be disabled for ignored addons. Uninstall SHALL be disabled when every selected addon is ignored. Switch source SHALL be disabled when the addon has fewer than two sources. Unpin SHALL be enabled only when a selected addon is pinned, Stop ignoring only when a selected addon is ignored, Fix metadata only when a selected addon has an invalid nfo file, and Unstar only when a selected addon is in the user catalogue. Browse SHALL open the addons dir in the desktop's file manager.

#### Scenario: Update disabled

- **WHEN** the user right-clicks an addon with no update
- **THEN** "Update" is shown disabled

#### Scenario: Ignored addon

- **WHEN** the user right-clicks an ignored addon
- **THEN** "Stop ignoring" is enabled and "Pin", "Uninstall" and "Update" are disabled

#### Scenario: Invalid nfo file

- **WHEN** the user right-clicks an addon whose nfo file is invalid
- **THEN** "Fix metadata" is enabled

#### Scenario: Valid nfo file

- **WHEN** the user right-clicks an addon whose nfo file is valid or absent
- **THEN** "Fix metadata" is disabled

### Requirement: Destructive actions are confirmed

Uninstall and Remove addons dir SHALL ask the user to confirm, naming what will be affected, before acting. Declining SHALL change nothing.

#### Scenario: Decline uninstall

- **WHEN** the user chooses Uninstall and then declines
- **THEN** no files are removed

### Requirement: Installed tab columns

The installed tab SHALL offer columns for source, name, description, tags, created date, updated date, size, installed version, available version, combined version, game version, status and starred. The columns shown and their order SHALL follow the `ui-selected-columns` preference; unknown column names in it SHALL be ignored. The combined version SHALL show the available version when an update exists, otherwise the installed version, prefixed with `(ignored)` or `(pinned)` where applicable. The size SHALL be the total size of the files in the addon's directories, in the largest unit that gives a value of one or more, to at most one decimal place. The game version SHALL be the versions declared by the `.toc` file used for the addons dir's game track, or, when none suits it, every valid version the primary directory's `.toc` files declare. The status is described in `bw/table-cells`. The strongbox 7 column name `uber-button` SHALL select it. Starred SHALL be `★` for an addon in the user catalogue, `☆` for another that is matched to the catalogue, and blank otherwise.

#### Scenario: Pinned display

- **WHEN** an addon is pinned at 1.2.3
- **THEN** its combined version shows `(pinned) 1.2.3`

#### Scenario: Warnings

- **WHEN** the log has two warnings about an addon and `ui-selected-columns` has `uber-button`
- **THEN** its status column is shown with `⚠ 2`

#### Scenario: Size of a bundle

- **WHEN** an addon has two directories holding files of 1 MiB and 2 MiB
- **THEN** its size shows as 3 MiB

#### Scenario: Size between units

- **WHEN** an addon's files total 1,572,864 bytes
- **THEN** its size shows as 1.5 MiB

#### Scenario: No suitable .toc

- **WHEN** a strict retail addons dir holds an addon whose only `.toc` declares interface version 11507
- **THEN** its game version shows `1.15.7`

#### Scenario: Unusable interface version

- **WHEN** an addon's only `.toc` declares interface version `00000`
- **THEN** its game version is blank

### Requirement: Rows reflect addon state

An addon row SHALL be marked when it has an update, when it is ignored, and while it is busy. Marks SHALL update as the addon's state changes, without reloading the tab.

#### Scenario: Update mark cleared

- **WHEN** an addon with an update is updated
- **THEN** its row is no longer marked as having an update

### Requirement: Headless operation for tests

Every workflow in this specification SHALL be completable under a virtual X display without a desktop, with all network requests answered by test fixtures.

#### Scenario: Full workflow

- **WHEN** the integration test adds an addons dir, searches for EveryAddon, installs it, makes a newer release available, updates it, and uninstalls it
- **THEN** each step's files and GUI rows are as specified, and no real network request is made

### Requirement: Tab column fitting

Each strongbox tab SHALL declare one stretch column, as defined by `bw/table-column-fitting`. All other declared columns SHALL be fit columns.

The stretch columns SHALL be:

| tab | stretch column | minimum width (characters) | maximum width after right-sizing (characters) |
|---|---|---|---|
| installed | description | 20 | 100 |
| search | description | 30 | 100 |
| files | name | 30 | none |

The fit columns SHALL have these maximum widths, on every tab that shows them. A fit column not listed SHALL have no maximum width.

| column | maximum width (characters) |
|---|---|
| name | 30 |
| tags | 20 |
| installed version | 25 |
| available version | 25 |
| combined version | 30 |

A width in characters is a multiple of the width of the digit `0` in the table's font. Most letters are narrower, so a name column 30 characters wide shows about 40 letters, which is the full name of about 99% of catalogue addons.

#### Scenario: Installed tab fills its width

- **WHEN** the installed tab shows addons and the window is wider than the shown columns need
- **THEN** the description column takes the blank space and no blank space remains after the last column

#### Scenario: Description hidden on the installed tab

- **WHEN** the `ui-selected-columns` preference does not include description
- **THEN** the last shown column takes the blank space

#### Scenario: Narrow window

- **WHEN** the installed tab is narrowed until the description column is at its minimum width
- **THEN** the name and version columns keep their widths and the description values are truncated

### Requirement: Numbers, sizes and dates sort by value

On the installed and search tabs the downloads, size, created date and updated date columns SHALL sort by value, as defined by `bw/table-sorting`.

#### Scenario: Sort search results by downloads

- **WHEN** the search tab shows addons with 11816, 23 and 2824 downloads and the user sorts by downloads
- **THEN** they are ordered 23, 2824, 11816

### Requirement: Users are told about metadata, not nfo files

Menus and dialogs SHALL say "metadata" and SHALL NOT mention nfo files. Log messages at INFO level and above SHALL say "nfo (metadata)" where they mention nfo files or data.

#### Scenario: Dialog

- **WHEN** an install is refused because it would overwrite an addon whose nfo file is invalid
- **THEN** the dialog names the addon, says its metadata is damaged and names "Fix metadata" as the way to repair it
- **AND** the dialog does not contain "nfo"

#### Scenario: Log

- **WHEN** an addons dir is loaded with an addon whose nfo file is invalid
- **THEN** the WARN message contains "nfo (metadata)" and names the file

### Requirement: An addon's data names the web page of each source

The data of an installed addon SHALL include the web address of the addon at each source it is available from, its current source first. A source strongbox does not support SHALL be left out.

#### Scenario: Two sources

- **WHEN** an addon from github `a/b` is also available from wowinterface as `123`
- **THEN** its data lists `https://github.com/a/b` and `https://www.wowinterface.com/downloads/info123`

### Requirement: Column presets

The installed tab's column menu SHALL offer these presets:

| preset | columns |
|---|---|
| Default | source, name, description, tags, created date, combined version, game version, status |
| Skinny | name, combined version, game version, status |
| Fat | every column but combined version |

Changes to the columns, their order and the sorting SHALL be saved to the settings.

#### Scenario: Kept

- **WHEN** the user chooses "Skinny", sorts by name and restarts strongbox
- **THEN** the installed tab shows those four columns, sorted by name

### Requirement: The selected addons dir stands out

The row of the selected addons dir SHALL be in bold, and no other row SHALL be.

#### Scenario: Another is selected

- **WHEN** the user selects another addons dir
- **THEN** its row is bold and the row of the first is not

### Requirement: Update all is on the installed tab

The installed tab SHALL have an "Update all" button. It, and the menu item, SHALL be disabled when no addon in the selected addons dir can be updated.

#### Scenario: Update found

- **WHEN** a refresh finds an update for an addon
- **THEN** "Update all" is enabled, and is disabled again once the addon is updated

### Requirement: An addon's status

The status of an installed addon SHALL have a mark when it is ignored, when it is pinned, naming the version, and when it can be updated, naming the version. Updating or re-installing addons SHALL show the progress of each from the start of the work until it is installed or has failed.

#### Scenario: Pinned

- **WHEN** an addon is pinned to 1.2.3 and has no warnings
- **THEN** its status is `✔ ⚫`, and pointing at it shows "no problems, pinned to 1.2.3"

#### Scenario: Update

- **WHEN** an addon can be updated to 1.3 and has one warning
- **THEN** its status is `⚠ 1 ↦`, and pointing at it shows "1 warning, 1.3 available"

#### Scenario: Waiting its turn

- **WHEN** two addons are updated and the first is being installed
- **THEN** the second still shows its progress, and each shows its status once it is done

### Requirement: Patch names

Pointing at an installed addon's game version SHALL show the name of each patch in it that has one. A patch without a name of its own SHALL have the name of its `major.minor` patch, else of its expansion.

#### Scenario: Two versions

- **WHEN** an addon's game version is `11.0.2, 3.4.3` and the user points at it
- **THEN** "The War Within" and "Wrath of the Lich King" are shown, each with its version

#### Scenario: Not known

- **WHEN** an addon's game version is `99.0.0` and the user points at it
- **THEN** nothing is shown

### Requirement: Starring from the table

Clicking an installed addon's star SHALL add it to the user catalogue, or remove it when it is there.

#### Scenario: Clicked twice

- **WHEN** the user clicks `☆` on an addon, then clicks it again
- **THEN** it shows `★` and is in the user catalogue, then shows `☆` and is not

#### Scenario: No match

- **WHEN** an addon has no match in the catalogue
- **THEN** its star is blank and clicking there changes nothing

### Requirement: Finding similar addons

One selected addon SHALL have "Find similar" in its context menu. It SHALL open the search tab, searched for the addon's label.

#### Scenario: Find similar

- **WHEN** the user chooses "Find similar" on an addon labelled `Bagnon`
- **THEN** the search tab is shown with `Bagnon` in its search box

### Requirement: Starting without an addons dir

While there is no addons dir, the installed tab SHALL show a message saying to add one with "File > New addons directory".

#### Scenario: First start

- **WHEN** strongbox starts with no addons dirs, and the user adds one
- **THEN** the message is shown, and then is not

### Requirement: Searching by an installed addon's tag

Clicking the tags of an installed addon SHALL list them. Choosing one SHALL show the search tab with that tag as its only filter and no search text.

#### Scenario: Tag chosen

- **WHEN** an installed addon has the tags `bags` and `bank` and the user chooses `bags`
- **THEN** the search tab lists the addons with the tag `bags`

### Requirement: Addons are counted in the status bar

When nothing is running the status bar SHALL show how many addons are in the catalogue, how many are installed in the selected addons dir, how many of those are matched to the catalogue, and how many addons dirs there are. It SHALL leave out what is not loaded. Clicking it SHALL show the statistics.

#### Scenario: Counts

- **WHEN** the catalogue has 6,139 addons and the selected of two addons dirs has 23, of which 5 are matched
- **THEN** the status bar shows "6,139 addons in catalogue, 23 installed addons, 5 matched, 2 addon dirs"

### Requirement: Statistics

Statistics SHALL show the number of addons in the catalogue and installed, in total and for each host, how many are starred, matched and ignored, the size of the installed addons, and GitHub's request limit: how many requests are allowed, how many are left, when that starts again and whether a token is used. The token itself SHALL NOT be shown. When GitHub cannot be asked, the rest SHALL be shown.

#### Scenario: Offline

- **WHEN** the user opens the statistics without a network
- **THEN** the counts are shown and GitHub's request limit is not

### Requirement: The theme is kept

Strongbox SHALL open in the theme last chosen.

#### Scenario: Restart

- **WHEN** the user chooses "Dark theme" and restarts strongbox
- **THEN** it opens dark, without being light first
