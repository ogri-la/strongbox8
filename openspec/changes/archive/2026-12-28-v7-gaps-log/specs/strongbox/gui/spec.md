# Spec Delta

## MODIFIED Requirements

### Requirement: Tabs

Strongbox SHALL present an "installed" tab listing addons dirs with the selected addons dir's addons as its children, a "search" tab listing catalogue addons, and a "log" tab last. The installed tab SHALL be shown first.

#### Scenario: Start

- **WHEN** strongbox starts with a selected addons dir holding two addons
- **THEN** the installed tab is shown with the addons dir expanded to its two addons

### Requirement: Menus

Strongbox SHALL contribute these menu items:

| menu | item | effect |
|---|---|---|
| File | Install addon from file | choose zip files and install them |
| File | Import addon | enter a URL and install it |
| File | New addons directory | choose a directory and add it |
| File | Update all | update all updateable addons |
| View | Refresh | refresh the selected addons dir and catalogue, asking each addon's host again |
| Catalogue | Switch catalogue | choose a catalogue location from a list |
| Catalogue | Refresh user catalogue | refresh the user catalogue |
| Cache | Clear HTTP cache | delete stored HTTP responses |
| Cache | Clear addon zips | delete the selected addons dir's downloaded zips |
| Cache | Clear catalogues | delete downloaded catalogues |
| Cache | Clear log files | delete log files, except the one being written |
| Cache | Clear all | do all four |
| Preferences | Preferences | edit `addon-zips-to-keep`, `keep-user-catalogue-updated` and `check-for-update` |

A menu item SHALL NOT exist without an implementation. Items that need an available addons dir SHALL be disabled when there is none.

#### Scenario: No placeholders

- **WHEN** any strongbox menu item is chosen
- **THEN** it performs its effect and does not log "not implemented"

#### Scenario: No addons dir

- **WHEN** no available addons dir exists
- **THEN** "Install addon from file", "Import addon", "Update all" and "Clear addon zips" are disabled

#### Scenario: Clear all without an addons dir

- **WHEN** no available addons dir exists and the user chooses "Clear all"
- **THEN** the HTTP cache, the catalogues and the log files are cleared

### Requirement: Installed tab columns

The installed tab SHALL offer columns for source, name, description, tags, created date, updated date, size, installed version, available version, combined version, game version and warnings. The columns shown SHALL follow the `ui-selected-columns` preference; unknown column names in it SHALL be ignored. The combined version SHALL show the available version when an update exists, otherwise the installed version, prefixed with `(ignored)` or `(pinned)` where applicable. The size SHALL be the total size of the files in the addon's directories, in the largest unit that gives a value of one or more, to at most one decimal place. The game version SHALL be the versions declared by the `.toc` file used for the addons dir's game track, or, when none suits it, every valid version the primary directory's `.toc` files declare. The warnings SHALL be the row's count from the log (see `bw/log`). The strongbox 7 column name `uber-button` SHALL select it.

#### Scenario: Pinned display

- **WHEN** an addon is pinned at 1.2.3
- **THEN** its combined version shows `(pinned) 1.2.3`

#### Scenario: Warnings

- **WHEN** the log has two warnings about an addon and `ui-selected-columns` has `uber-button`
- **THEN** its warnings column is shown with `2 warnings`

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
