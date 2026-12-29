# bw/properties Specification

## Purpose
Shows everything the application holds about one item, in the same way for every type of item, with what can be done to it.

## Requirements

### Requirement: Properties shows an item's raw data

"Properties" in a row's context menu SHALL open the side panel with the row's name, its type, and the item's data as names and values, in the order the item declares them. A value holding other values SHALL be a row that can be expanded, and SHALL start collapsed. A list of plain values SHALL be one row, with the values sorted. It SHALL work for every type of item without the provider doing anything. "Properties" SHALL be disabled unless exactly one row is selected.

#### Scenario: Addon

- **WHEN** the user chooses "Properties" on an addon with two releases
- **THEN** the panel names the addon, and its data has a row for the releases that expands to two rows

#### Scenario: Log message

- **WHEN** the user chooses "Properties" on a row of the log tab
- **THEN** the panel shows the whole message and its details

#### Scenario: Set of values

- **WHEN** an item holds the set of `retail` and `classic`
- **THEN** its row shows `classic, retail` each time it is drawn

#### Scenario: Several rows selected

- **WHEN** three rows are selected
- **THEN** "Properties" is disabled

### Requirement: The panel stays with the selection

While Properties is open, selecting another row SHALL show that row's item. When the item changes, the panel SHALL show the change, keeping expanded rows expanded. When the item is gone, or no single row is selected, the panel SHALL say so and SHALL NOT show the old data as though it were current.

#### Scenario: Another row

- **WHEN** Properties is open on `a` and the user selects `b`
- **THEN** the panel shows `b`

#### Scenario: Item changed

- **WHEN** Properties is open on an addon at version 1.2.3 and the addon is updated to 1.2.4
- **THEN** the panel shows 1.2.4

#### Scenario: Item removed

- **WHEN** Properties is open on an addon and the addon is uninstalled
- **THEN** the panel shows no data and no buttons

### Requirement: Properties offers the item's actions

The panel SHALL have a button for each service that applies to the item and is enabled in its context menu, in the same order, and "Show log". A service that needs input SHALL open its form in the panel. When the form is submitted or closed, Properties SHALL be shown again.

#### Scenario: Actions follow the item's state

- **WHEN** Properties is open on an addon and the user chooses "Pin"
- **THEN** the panel then has an "Unpin" button and no "Pin" button

#### Scenario: Action with a form

- **WHEN** Properties is open on an addons dir, and the user chooses "Set game track" and submits the form
- **THEN** Properties is shown again with the new game track

### Requirement: Links can be opened

A value that is an `https` URL SHALL open in the web browser when it is clicked. A value that is a `file` URL SHALL open its directory in the file manager. Links SHALL look different from other values. No other value SHALL be opened, and a value SHALL NOT be passed to a shell.

#### Scenario: Web page

- **WHEN** the user clicks the value `https://github.com/a/b`
- **THEN** it opens in the web browser

#### Scenario: File

- **WHEN** the user clicks the value `file:///wow/AddOns/EveryAddon/EveryAddon.toc`
- **THEN** the file manager opens `/wow/AddOns/EveryAddon` and the file is not opened

#### Scenario: Not a link

- **WHEN** an item has the values `http://example.org`, `javascript:alert(1)` and `--help`
- **THEN** none of them is shown as a link or can be opened

### Requirement: Copy as JSON

The panel SHALL have a "Copy as JSON" button that puts the item's data on the clipboard as indented JSON.

#### Scenario: Copied

- **WHEN** the user chooses "Copy as JSON" on an addons dir
- **THEN** the clipboard holds a JSON object with its path, game track and strictness

### Requirement: A provider can open Properties

A provider SHALL be able to open Properties for a result, in the current tab, whether or not a tab lists it.

#### Scenario: Not in a tab

- **WHEN** a provider opens Properties for a result that no tab shows
- **THEN** the current tab's side panel shows that result
