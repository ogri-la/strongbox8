# bw/table-sorting Specification

## Purpose
Defines how a GUI tab's table orders its rows when the user sorts by a column, so that numbers, sizes and dates order by what they are and not by how they are written.

## Requirements

### Requirement: Columns sort by value

An item SHALL be able to give a sort value for any of its columns, separate from the text shown. Sorting by a column SHALL order rows by their sort values, and by the text shown for an item that gives none. The sort value SHALL NOT be shown to the user, SHALL NOT affect a column's width and SHALL NOT be searched.

#### Scenario: Numbers

- **WHEN** a table shows the values 11816, 23 and 2824 with numeric sort values, and the user sorts by that column
- **THEN** the rows are ordered 23, 2824, 11816

#### Scenario: Text differs from the sort value

- **WHEN** rows show "3 weeks ago" and "1 month ago" with dates as their sort values, and the user sorts by that column
- **THEN** the row showing "1 month ago" comes first

#### Scenario: Blank values

- **WHEN** a row has no text and no sort value in the sorted column
- **THEN** it comes before every row that has one in ascending order

#### Scenario: Search

- **WHEN** the user searches for text found only in a sort value
- **THEN** the row is not matched

#### Scenario: Updated row

- **WHEN** a row's item changes, and the user then sorts by the changed column
- **THEN** the row is ordered by its new sort value

### Requirement: A sorted table stays sorted

While a table is sorted, a row that is added or changed SHALL take its sorted place without the user sorting again. Rows below another SHALL be sorted among themselves. The selected rows and the expanded rows SHALL stay so.

#### Scenario: Row added

- **WHEN** a table sorted by name shows a, b and e, and a row named c is added
- **THEN** the rows are a, b, c, e

#### Scenario: Row changed

- **WHEN** a table sorted by name shows a, b and e, a is selected, and a is renamed to d
- **THEN** the rows are b, d, e and d is selected
