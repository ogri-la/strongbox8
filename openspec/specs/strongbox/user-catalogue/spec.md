# strongbox/user-catalogue Specification

## Purpose

Keeps the user's own catalogue of addons: favourites and addons imported by URL, preserved across catalogue switches and refreshed when asked.

## Requirements

### Requirement: User catalogue file

The user catalogue SHALL be stored as `user-catalogue.json` in the config directory, in the catalogue format. It SHALL be written only with valid data, with today's date as its datestamp, atomically. An unreadable user catalogue SHALL be logged at WARN level, treated as empty, and SHALL NOT be overwritten until the user next changes the user catalogue; before that write it SHALL be preserved as `user-catalogue.json.<timestamp>.invalid`.

#### Scenario: Missing file

- **WHEN** no user catalogue file exists
- **THEN** the user catalogue is empty and no file is created until an addon is added

### Requirement: Starring catalogue addons

The user SHALL be able to add a catalogue addon to the user catalogue, and remove one from it. An installed addon matched to the catalogue SHALL be addable the same way. Adding an addon already present SHALL leave one entry. Removing an addon not present SHALL change nothing. Each change SHALL be saved. Addons in the user catalogue SHALL be shown as starred in the search tab.

#### Scenario: Add three times

- **WHEN** the user adds the same addon three times
- **THEN** the user catalogue holds one entry for it

#### Scenario: Unmatched installed addon

- **WHEN** the user tries to star an installed addon that is not matched to the catalogue
- **THEN** the user catalogue is unchanged and the user is told the addon has no catalogue entry

### Requirement: Refreshing the user catalogue

The user SHALL be able to refresh the user catalogue. Each entry SHALL be replaced by the matching entry from the full catalogue, by source and source ID, or failing that by looking the addon up at its host by URL. An entry that cannot be found SHALL be kept unchanged. A failure looking up one entry SHALL NOT stop the others. The refreshed user catalogue SHALL be written once at the end.

#### Scenario: Newer data pulled

- **WHEN** a user catalogue entry has 10 downloads and the full catalogue lists the same addon with 20
- **THEN** after refreshing, the entry has 20 downloads

#### Scenario: Host lookup fails

- **WHEN** one entry's host returns an error
- **THEN** that entry is unchanged and the other entries are refreshed

### Requirement: Scheduled refresh

When the `keep-user-catalogue-updated` preference is on and the user catalogue's datestamp is more than 28 days old, the startup refresh SHALL refresh the user catalogue after checking for updates.

#### Scenario: Stale user catalogue

- **WHEN** the preference is on and the user catalogue is dated 40 days ago
- **THEN** the user catalogue is refreshed during the startup refresh

#### Scenario: Preference off

- **WHEN** the preference is off and the user catalogue is dated 40 days ago
- **THEN** the user catalogue is not refreshed

### Requirement: User catalogue entries are validated as catalogue entries

The user catalogue SHALL be read with the catalogue validation rules, field rules included. An entry that fails SHALL be discarded with a WARN naming it, leaving the rest. This SHALL apply equally to a user catalogue imported from strongbox 7. A user catalogue whose entries were discarded SHALL be preserved as `user-catalogue.json.<timestamp>.invalid` before it is next written.

#### Scenario: Invalid entry in the user catalogue

- **WHEN** the user catalogue has two entries and one has source ID `../x` with source `github`
- **THEN** the other entry is loaded
- **AND** a WARN names the discarded entry

#### Scenario: Preserved before writing

- **WHEN** an entry was discarded on reading and the user catalogue is next written
- **THEN** the file as it was is kept as `user-catalogue.json.<timestamp>.invalid` before the new user catalogue is written

### Requirement: Starring shows on installed addons

Adding an addon to the user catalogue or removing it SHALL show at once on every installed addon matched to it. An addon found only in the user catalogue SHALL stay matched after it is removed, until installed addons are next matched.

#### Scenario: Star then unstar

- **WHEN** the user stars an installed addon, then unstars it
- **THEN** its star appears, then goes, without a refresh

#### Scenario: Known only from the user catalogue

- **WHEN** an installed addon is only in the user catalogue and the user unstars it
- **THEN** its star goes and its row is otherwise the same
