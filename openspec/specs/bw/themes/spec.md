# bw/themes Specification

## Purpose
Lets the user have the application in light or dark colours that can be read.

## Requirements

### Requirement: Light and dark themes

Boardwalk SHALL have a light and a dark theme. "View" SHALL list them, the one in use ticked, and choosing one SHALL change everything in the window at once, keeping the rows, selection, side panel and search as they are. What is made afterwards SHALL be in the same theme.

#### Scenario: Change to dark

- **WHEN** the light theme is in use, a busy row and Properties are shown, and the user chooses "Dark theme"
- **THEN** the table, the busy row, Properties and the menus have the dark theme's colours, and the row is still busy

#### Scenario: Made afterwards

- **WHEN** the dark theme is in use and a row is added, a menu is opened and a tooltip is shown
- **THEN** each has the dark theme's colours

### Requirement: The provider keeps the theme

A provider SHALL be able to give the theme to start with, and SHALL be told when the user changes it. The window SHALL NOT be shown in another theme first. A name that is not a theme SHALL be named in a WARN, and the light theme used.

#### Scenario: Starts dark

- **WHEN** the provider gives the dark theme before the GUI starts
- **THEN** the window is dark when it is first shown, and the provider is not told of a change

### Requirement: Text can be read

In each theme, text SHALL have a contrast with its background of at least 4.5 to 1, and text that is disabled or muted at least 3 to 1.

#### Scenario: Every pair

- **WHEN** the contrast of each text colour with each background it is shown on is worked out, for both themes
- **THEN** none is below its limit
