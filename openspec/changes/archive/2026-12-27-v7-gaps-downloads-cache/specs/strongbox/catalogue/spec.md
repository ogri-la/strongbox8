# Spec Delta

## ADDED Requirements

### Requirement: Clearing catalogues

The user SHALL be able to delete every downloaded catalogue from the data directory. The user catalogue SHALL NOT be deleted. The catalogue already loaded SHALL stay loaded until the next refresh, which downloads it again.

#### Scenario: Cleared

- **WHEN** the short and full catalogues have been downloaded and the user clears catalogues
- **THEN** neither file exists, the user catalogue is unchanged, and the search tab still lists addons

## MODIFIED Requirements

### Requirement: Catalogue freshness

The selected catalogue SHALL be stored locally as `<name>-catalogue.json` in the data directory. It SHALL be downloaded when no local copy exists, or when the local copy is older than one hour at refresh time, unless its host says it has not changed. A failed download SHALL leave any existing local copy unchanged and SHALL NOT leave a partial or empty file behind. A failure SHALL be logged at WARN level with the host's response, and the existing local copy SHALL still be used.

#### Scenario: Fresh copy reused

- **WHEN** the local catalogue was downloaded ten minutes ago and the user refreshes
- **THEN** the catalogue is not downloaded again

#### Scenario: Stale copy refreshed

- **WHEN** the local catalogue is two hours old and the user refreshes
- **THEN** its host is asked for it, and it is downloaded again when it has changed

#### Scenario: Server error keeps the old copy

- **WHEN** the catalogue host responds with HTTP 500
- **THEN** the previous local catalogue is unchanged and used
- **AND** a WARN reports the failure

#### Scenario: Server error with no copy

- **WHEN** no local catalogue exists and the host responds with HTTP 500
- **THEN** no catalogue file is created
- **AND** installed addons are still shown, unmatched
