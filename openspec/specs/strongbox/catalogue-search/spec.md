# strongbox/catalogue-search Specification

## Purpose

Lets the user find addons in the loaded catalogue to install.

## Requirements

### Requirement: Text search

The search tab SHALL list the catalogue addons whose label, name or description contains the search text, compared case-insensitively. Empty search text SHALL list every catalogue addon. Results SHALL keep catalogue order. The rows of addons already installed SHALL be dimmed. When nothing matches, the tab SHALL say so.

#### Scenario: Substring of label

- **WHEN** the catalogue holds Chinchilla and the search text is `chin`
- **THEN** Chinchilla is listed

#### Scenario: Description match

- **WHEN** an addon's description contains `Auction House` and the search text is `auction`
- **THEN** the addon is listed

#### Scenario: Empty catalogue

- **WHEN** no catalogue is loaded and the user searches
- **THEN** no results are listed and no error is shown

#### Scenario: Nothing found

- **WHEN** no addon matches the search text
- **THEN** the tab shows "No addons found"

### Requirement: Search reflects the loaded catalogue

The search results SHALL be replaced, not appended, when the catalogue is switched or reloaded, and SHALL include user catalogue addons.

#### Scenario: Switch catalogue

- **WHEN** the user switches from the short to the github catalogue
- **THEN** only the github catalogue's addons, plus user catalogue addons, are listed

### Requirement: Search filters

The search tab SHALL be able to show only starred addons, only addons from chosen hosts, and only addons with any or all of chosen tags. Strongbox SHALL offer the hosts that the listed addons come from.

#### Scenario: Starred from one host

- **WHEN** the user ticks "starred only" and chooses the host github
- **THEN** only addons from github in the user catalogue are listed

#### Scenario: No tags

- **WHEN** the user chooses the tag `bags`
- **THEN** an addon without tags is not listed

### Requirement: Search tab columns

The search tab SHALL offer columns for starred, install, source, name, description, tags, updated date and downloads, all shown by default and in that order. Choosing them, their order and the sorting SHALL work and be kept as in the installed tab. Downloads SHALL have a comma between thousands.

#### Scenario: Downloads

- **WHEN** an addon has been downloaded 11816 times
- **THEN** its downloads show `11,816`

#### Scenario: Kept

- **WHEN** the user hides the source, sorts by downloads and restarts strongbox
- **THEN** the search tab has no source column and is sorted by downloads

### Requirement: Installing from the search tab

The install column SHALL show `install` for an addon that is not installed in the selected addons dir and `installed` for one that is, and SHALL be blank when there is no addons dir to install into. Clicking `install` SHALL install that addon. "Install selected" SHALL install the selected addons that are not installed. Both SHALL then show the installed tab.

#### Scenario: Clicked

- **WHEN** the user clicks `install` on an addon while two others are selected
- **THEN** only that addon is installed, and it then shows `installed`

#### Scenario: Some are installed

- **WHEN** three addons are selected and one is already installed
- **THEN** the button shows "Install selected (2)" and installs those two

### Requirement: Starring in the search tab

Clicking an addon's star SHALL add it to the user catalogue, or remove it when it is there. Nothing else about the addons listed SHALL change.

#### Scenario: Others stay installed

- **WHEN** one addon is installed and the user stars another
- **THEN** the first still shows `installed`

#### Scenario: Unstarred while filtered

- **WHEN** only starred addons are shown and the user clicks the star of one
- **THEN** it is removed from the user catalogue and is no longer listed
