# bw/menus Specification

## Purpose
Lets boardwalk and its providers offer what they do from menus and the keyboard.

## Requirements

### Requirement: Menu items follow the application's state

Each time a menu opens, an item that cannot be used SHALL be disabled, and an item with a tick SHALL be ticked when it is on. What cannot be used SHALL be shown disabled, not hidden, and a menu with no items SHALL be disabled. A menu item SHALL be able to call a service with arguments, without a form when it needs no others.

#### Scenario: Tick

- **WHEN** an item's setting is on and the user chooses the item, turning it off
- **THEN** it is not ticked the next time the menu opens

#### Scenario: Arguments

- **WHEN** two items call one service with the arguments `short` and `full`, and the user chooses the second
- **THEN** the service is called with `full` and no form is opened

### Requirement: Keyboard shortcuts

A menu item SHALL be able to have a key, shown beside it. Pressing the key SHALL do what choosing the item does, whichever tab or text box has the keyboard, and nothing while the item is disabled. A key that is not valid or is already used SHALL be named in a WARN and left out. Ctrl+Q SHALL quit. Esc SHALL close the side panel of the current tab.

#### Scenario: From a text box

- **WHEN** the search box has the keyboard and the user presses F5, the key of "Refresh"
- **THEN** "Refresh" is called and the search box is as it was

#### Scenario: Disabled

- **WHEN** an item is disabled and its key is pressed
- **THEN** nothing happens

#### Scenario: Used twice

- **WHEN** two items have the key F5
- **THEN** the first keeps it, and a WARN names the second

#### Scenario: Close Properties

- **WHEN** Properties is open and the user presses Esc
- **THEN** it is closed

### Requirement: Menus open with Alt

Each menu SHALL have an underlined letter that no other menu has, and Alt with that letter SHALL open it.

#### Scenario: Same first letter

- **WHEN** there are menus named Catalogue and Cache
- **THEN** Alt+C opens Catalogue and Alt+A opens Cache

### Requirement: Tabs are in the View menu

"View" SHALL list the tabs, the current one ticked, and choosing one SHALL show it.

#### Scenario: Another tab

- **WHEN** the installed tab is shown and the user chooses "search" in "View"
- **THEN** the search tab is shown, and is ticked the next time "View" opens

### Requirement: About has links

"About" SHALL show the application's name, what the provider says of it, and a newer version when one is known. A web address in it SHALL be clicked to open it.

#### Scenario: Link

- **WHEN** the text of "About" has the line `https://github.com/ogri-la/strongbox` and the user clicks it
- **THEN** that page is opened
