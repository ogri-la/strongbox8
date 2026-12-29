# bw/tab-filters Specification

## Purpose
Lets the user narrow a table to the rows with certain values, alongside searching its text.

## Requirements

### Requirement: A tab can be filtered by a column

A provider SHALL be able to declare filters on a tab, each for one column: a tick box for one value, a menu of the values the column has, or values chosen from the rows. A row SHALL be shown only when it matches the search text and every filter. A filter with nothing chosen SHALL match every row.

#### Scenario: Two filters

- **WHEN** "starred only" is ticked and the host `github` is chosen
- **THEN** only starred rows from github are shown

#### Scenario: Values in the menu

- **WHEN** a table has rows from github and wowinterface, and the host menu is opened
- **THEN** it lists those two, and after the last wowinterface row is removed it lists only github

### Requirement: Cells with several values

A column whose cells hold several values SHALL match when a row has any of the values chosen, or all of them, as the user chooses. Clicking such a cell SHALL list its values, and choosing one SHALL add it to the filter. Each value chosen SHALL be shown beside the search box, where clicking it removes it.

#### Scenario: Any, then all

- **WHEN** rows have the tags `bags, bank`, `bags` and none, and `bags` and `bank` are chosen
- **THEN** "any of" shows the first two, and "all of" shows only the first

#### Scenario: Removed

- **WHEN** `bags` is the only value chosen and the user clicks it beside the search box
- **THEN** every row is shown and "any of" is no longer shown

### Requirement: Search and filters stay in force

A row that is added or changed SHALL be shown only if it matches the search text and filters at that time.

#### Scenario: Arrives during a search

- **WHEN** the search text is `bagnon` and a row that does not match it is added
- **THEN** the row is not shown until the search text is removed

#### Scenario: Stops matching

- **WHEN** "starred only" is ticked and a starred row stops being starred
- **THEN** it is no longer shown

### Requirement: Clearing

A tab with filters SHALL have a "Clear" button, enabled when there is search text or a value chosen. It SHALL empty the search box and every filter.

#### Scenario: Cleared

- **WHEN** there is search text and a host is chosen, and the user clicks "Clear"
- **THEN** every row is shown, the search box is empty and "Clear" is disabled
