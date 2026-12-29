# bw/tab-toolbar Specification

## Purpose
Lets a provider put its most used actions where they are needed, and explain a tab that has nothing in it.

## Requirements

### Requirement: A tab can have buttons

A provider SHALL be able to declare buttons for its services on a tab, and boardwalk SHALL place them beside the search box. A button SHALL be disabled while its service does not apply, and SHALL follow the application's state without the tab being reloaded. A button whose service accepts items SHALL act on the selected rows it applies to and show how many there are, and SHALL be disabled when there are none.

#### Scenario: Starts to apply

- **WHEN** a button's service does not apply, and a result then changes so that it does
- **THEN** the button is enabled

#### Scenario: Unknown service

- **WHEN** a provider declares a button for a service that does not exist
- **THEN** a WARN names the service, and the other buttons are shown

#### Scenario: Provider failed to start

- **WHEN** a provider that declares a button fails to start
- **THEN** the button is not shown

#### Scenario: Selected rows

- **WHEN** a button's service accepts items, and three rows are selected of which it applies to two
- **THEN** the button is enabled, shows 2, and acts on those two

### Requirement: An empty tab can have a message

A provider SHALL be able to declare a message for a tab to show while its table has no rows. It SHALL go as soon as there is a row. It SHALL be able to declare another to show while the table has rows and none matches the search and filters.

#### Scenario: First row

- **WHEN** a tab with a message has no rows and a row is added
- **THEN** the message is no longer shown

#### Scenario: Nothing matches

- **WHEN** a tab with both messages has rows and the search text matches none
- **THEN** the second message is shown, and goes when the search text is removed

### Requirement: A tab can be searched by a provider

A provider SHALL be able to bring a tab to the front with text in its search box or a value chosen in one of its filters, and the tab SHALL show the rows that match it. Any search text and filters there were before SHALL be cleared.

#### Scenario: Searched

- **WHEN** a provider searches a tab for `bagnon`
- **THEN** that tab is shown, its search box holds `bagnon` and only matching rows are shown

#### Scenario: Filtered before

- **WHEN** a tab is filtered to starred rows and a provider searches it for `bagnon`
- **THEN** rows that match `bagnon` are shown, starred or not
