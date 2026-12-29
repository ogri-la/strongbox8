# Spec Delta

## MODIFIED Requirements

### Requirement: Ignore and stop ignoring

The user SHALL be able to ignore one or several selected addons that are installed and not ignored, and to stop ignoring ignored addons. Each change SHALL be written to nfo data as defined for ignore flag editing, and the addons SHALL be re-evaluated. An addon that is no longer ignored SHALL be matched with the catalogue and checked for updates. A failure to do either SHALL NOT make stopping ignoring fail.

#### Scenario: Ignore

- **WHEN** the user ignores EveryAddon
- **THEN** EveryAddon is shown as ignored and has no update

#### Scenario: Stop ignoring a group

- **WHEN** one member of a group is ignored and the user stops ignoring the group
- **THEN** no member of the group is ignored

#### Scenario: Update found after stopping ignoring

- **WHEN** an addon was ignored when strongbox started, its host has a newer release, and the user stops ignoring it
- **THEN** the addon is marked as having an update, without a refresh

#### Scenario: Offline

- **WHEN** the user stops ignoring an addon and its host cannot be reached
- **THEN** the addon is no longer ignored, and a WARN reports the failed check
