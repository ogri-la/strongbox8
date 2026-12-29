# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
