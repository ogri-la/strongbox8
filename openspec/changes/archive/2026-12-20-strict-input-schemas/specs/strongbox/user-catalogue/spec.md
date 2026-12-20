## ADDED Requirements

### Requirement: User catalogue entries are validated as catalogue entries

The user catalogue SHALL be read with the catalogue validation rules, field rules included. An entry that fails SHALL be discarded with a WARN naming it, leaving the rest. This SHALL apply equally to a user catalogue imported from strongbox 7. A user catalogue whose entries were discarded SHALL be preserved as `user-catalogue.json.<timestamp>.invalid` before it is next written.

#### Scenario: Invalid entry in the user catalogue

- **WHEN** the user catalogue has two entries and one has source ID `../x` with source `github`
- **THEN** the other entry is loaded
- **AND** a WARN names the discarded entry

#### Scenario: Preserved before writing

- **WHEN** an entry was discarded on reading and the user then stars an addon
- **THEN** the file as it was is kept as `user-catalogue.json.<timestamp>.invalid` before the new user catalogue is written
