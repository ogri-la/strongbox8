# bw/table-layout Specification

## Purpose
Lets the user choose which columns a table shows, in what order, and how it is sorted, and lets a provider keep that choice.

## Requirements

### Requirement: The user chooses a table's columns

A tab whose provider offers a choice of columns SHALL have a column menu, opened by right-clicking a column heading or from "View > Columns". It SHALL list the provider's presets, then every column the tab offers, ticked when shown. Choosing a preset SHALL show its columns, in its order. Choosing a column SHALL show or hide it. The last column shown SHALL NOT be hidden. A column shown again SHALL take its usual place among the columns shown.

#### Scenario: Hide a column

- **WHEN** a table shows name, size and version, and the user chooses "size" in the column menu
- **THEN** the table shows name and version, and "size" is not ticked

#### Scenario: Preset, then changed

- **WHEN** the user chooses a preset of name and version, then chooses "size"
- **THEN** the table shows name, size and version

#### Scenario: Last column

- **WHEN** only name is shown
- **THEN** its item in the column menu is disabled

### Requirement: Columns keep the place they are dragged to

A column heading dragged to another place SHALL stay there when another column is then shown or hidden. Rows added or changed afterwards SHALL have each value under its own heading.

#### Scenario: Drag, then hide another

- **WHEN** the user drags version before name, then hides size
- **THEN** version is still before name

#### Scenario: Drag, then a row changes

- **WHEN** the user drags version before name, and a row's version changes
- **THEN** the new version is shown under version

### Requirement: The provider keeps the layout

A provider SHALL be able to give a tab its columns, their order and its sorting, and SHALL be told when the user changes any of them. It SHALL NOT be told of a layout it gave. A column that the tab does not offer SHALL be ignored.

#### Scenario: Changed by the user

- **WHEN** the user sorts by version, then also by name
- **THEN** the provider is told the table is sorted by version, then by name

#### Scenario: Given by the provider

- **WHEN** the provider gives the tab a layout sorted by version
- **THEN** the table is sorted by version and the provider is not told of a change

### Requirement: Sorting can be removed

The column menu SHALL have "No sorting", enabled when the table is sorted. It SHALL return the rows to the order the provider gave them in.

#### Scenario: Removed

- **WHEN** a table is sorted by version and the user chooses "No sorting"
- **THEN** the rows are in the provider's order and the provider is told there is no sorting
