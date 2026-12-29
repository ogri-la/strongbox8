# Spec Delta

## ADDED Requirements

### Requirement: A sorted table stays sorted

While a table is sorted, a row that is added or changed SHALL take its sorted place without the user sorting again. Rows below another SHALL be sorted among themselves. The selected rows and the expanded rows SHALL stay so.

#### Scenario: Row added

- **WHEN** a table sorted by name shows a, b and e, and a row named c is added
- **THEN** the rows are a, b, c, e

#### Scenario: Row changed

- **WHEN** a table sorted by name shows a, b and e, a is selected, and a is renamed to d
- **THEN** the rows are b, d, e and d is selected
