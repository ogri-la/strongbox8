# Spec Delta

## ADDED Requirements

### Requirement: Updates for another game track

Checking an addon that can be updated SHALL log a WARN about the addon when its update is not for the addons dir's own game track, naming both. When the user checks or updates an addon, its counts SHALL be restarted first.

#### Scenario: Another game track

- **WHEN** an addon in a relaxed retail addons dir has an update for classic only
- **THEN** checking it logs a WARN about it that the update is for Classic and the addons dir is for Retail

#### Scenario: Updated

- **WHEN** an addon with that warning is updated
- **THEN** its row no longer counts the warning

## MODIFIED Requirements

### Requirement: Checks run in parallel and show progress

Checking all addons SHALL check addons concurrently, with a bounded number of simultaneous requests. Each addon SHALL be marked busy while it is checked. A failure checking one addon SHALL be logged at WARN about that addon and SHALL NOT stop the others. The user SHALL be able to check one or several selected addons on demand.

#### Scenario: One host fails

- **WHEN** github returns HTTP 500 for one addon and the other addons' hosts respond
- **THEN** the other addons are checked and marked
- **AND** the failed addon's row shows `1 warning`

#### Scenario: Busy marker

- **WHEN** an addon is being checked
- **THEN** its row is shown as busy until its check completes
