# Spec Delta

## ADDED Requirements

### Requirement: Refresh asks hosts again

When the user chooses Refresh, every stored HTTP response SHALL be expired first, so each addon's host is asked again. The refresh at startup, and those after adding or selecting an addons dir, SHALL NOT expire stored responses.

#### Scenario: New release

- **WHEN** an addon was checked 10 minutes ago, a new release has been published since, and the user chooses Refresh
- **THEN** the new release is offered as the update

#### Scenario: Restarted

- **WHEN** addons were checked 10 minutes ago and strongbox is restarted
- **THEN** checking those addons makes no request to their hosts
