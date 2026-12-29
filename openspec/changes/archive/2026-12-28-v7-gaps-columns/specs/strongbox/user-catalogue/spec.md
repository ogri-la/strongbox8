# Spec Delta

## ADDED Requirements

### Requirement: Starring shows on installed addons

Adding an addon to the user catalogue or removing it SHALL show at once on every installed addon matched to it. An addon found only in the user catalogue SHALL stay matched after it is removed, until installed addons are next matched.

#### Scenario: Star then unstar

- **WHEN** the user stars an installed addon, then unstars it
- **THEN** its star appears, then goes, without a refresh

#### Scenario: Known only from the user catalogue

- **WHEN** an installed addon is only in the user catalogue and the user unstars it
- **THEN** its star goes and its row is otherwise the same
