# bw/table-cells Specification

## Purpose
Lets a table's cells do more than show text: act when clicked, explain themselves when pointed at, and show how a row is doing.

## Requirements

### Requirement: A column can have actions

A provider SHALL be able to give a column services. Clicking a cell in it SHALL run the first of them that applies to that row, for that row only. A click with Shift or Control, and one released in another cell, SHALL only select. The arrow that expands a row SHALL NOT count as its cell.

#### Scenario: First that applies

- **WHEN** a column has the services `on` and `off`, only `off` applies to a row, and its cell is clicked
- **THEN** `off` runs for that row

#### Scenario: Other rows selected

- **WHEN** three rows are selected and the cell of a fourth is clicked
- **THEN** the service runs for the fourth only

### Requirement: A cell can explain itself

A provider SHALL be able to give a column text to show for a row when the pointer rests on its cell. It SHALL go when the pointer leaves the cell. Empty text SHALL show nothing.

#### Scenario: Pointed at

- **WHEN** the pointer rests on a cell whose text is "Dragonflight", then leaves the table
- **THEN** "Dragonflight" is shown beside the pointer, and then is not

### Requirement: Status column

A tab SHALL be able to have a status column. It SHALL show the row's errors and warnings from the log, or `✔` when there are none and the provider has a status for the row, then the marks the provider gives. Pointing at it SHALL give all of them in words. Clicking it SHALL open Properties for the row. Sorting by it SHALL put errors first, then warnings.

#### Scenario: No problems

- **WHEN** nothing is logged about a row and the provider gives it the mark `↦`, "update available"
- **THEN** its status is `✔ ↦`, and pointing at it shows "no problems, update available"

#### Scenario: Problems and a mark

- **WHEN** a row has one error, two warnings and the mark `⚪`
- **THEN** its status is `✖ 1 ⚠ 2 ⚪`

#### Scenario: No status

- **WHEN** nothing is logged about a row that the provider has no status for
- **THEN** its status is blank

### Requirement: Progress in the status column

While a job about a row runs, its status SHALL be a progress bar at the job's progress, or a moving bar when the size of the job is not known. The bar SHALL stay with its row when the table is sorted or searched, or the row's result changes. Clicking it SHALL do what clicking any other cell does. When the job ends the status SHALL return.

#### Scenario: Half done

- **WHEN** a job about a row is at 50 of 100 and the table is then sorted
- **THEN** that row has a bar that is half full, and no other row has one

#### Scenario: Selected by its bar

- **WHEN** the user clicks a progress bar
- **THEN** its row is selected

#### Scenario: Finished

- **WHEN** the job finishes
- **THEN** the row shows its status and no bar
