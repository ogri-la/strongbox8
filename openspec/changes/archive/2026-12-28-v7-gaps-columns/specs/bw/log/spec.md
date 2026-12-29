# Spec Delta

## MODIFIED Requirements

### Requirement: Rows show their counts

A tab SHALL be able to have a status column (see `bw/table-cells`) showing how many warnings and errors the log has about a row and the rows below it, such as `✖ 1 ⚠ 2`, and in words when pointed at. It SHALL change when a message is logged or counts are restarted, without the row's result changing, and SHALL be right after a result is replaced by another with the same ID.

#### Scenario: About a child

- **WHEN** a WARN about a result two levels below `a` is logged
- **THEN** the row for `a` shows `⚠ 1`

#### Scenario: Result replaced

- **WHEN** `a` has one warning and is replaced by a new result with the same ID
- **THEN** its row still shows `⚠ 1`
