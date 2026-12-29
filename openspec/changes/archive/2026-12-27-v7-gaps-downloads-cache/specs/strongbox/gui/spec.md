# Spec Delta

## MODIFIED Requirements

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
| Cache | Clear all | do all three |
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
- **THEN** the HTTP cache and the catalogues are cleared
