# Spec Delta

## ADDED Requirements

### Requirement: Column presets

The installed tab's column menu SHALL offer these presets:

| preset | columns |
|---|---|
| Default | source, name, description, tags, created date, combined version, game version, status |
| Skinny | name, combined version, game version, status |
| Fat | every column but combined version |

Changes to the columns, their order and the sorting SHALL be saved to the settings.

#### Scenario: Kept

- **WHEN** the user chooses "Skinny", sorts by name and restarts strongbox
- **THEN** the installed tab shows those four columns, sorted by name

### Requirement: The selected addons dir stands out

The row of the selected addons dir SHALL be in bold, and no other row SHALL be.

#### Scenario: Another is selected

- **WHEN** the user selects another addons dir
- **THEN** its row is bold and the row of the first is not

### Requirement: Update all is on the installed tab

The installed tab SHALL have an "Update all" button. It, and the menu item, SHALL be disabled when no addon in the selected addons dir can be updated.

#### Scenario: Update found

- **WHEN** a refresh finds an update for an addon
- **THEN** "Update all" is enabled, and is disabled again once the addon is updated

### Requirement: An addon's status

The status of an installed addon SHALL have a mark when it is ignored, when it is pinned, naming the version, and when it can be updated, naming the version. Updating or re-installing addons SHALL show the progress of each from the start of the work until it is installed or has failed.

#### Scenario: Pinned

- **WHEN** an addon is pinned to 1.2.3 and has no warnings
- **THEN** its status is `✔ ⚫`, and pointing at it shows "no problems, pinned to 1.2.3"

#### Scenario: Update

- **WHEN** an addon can be updated to 1.3 and has one warning
- **THEN** its status is `⚠ 1 ↦`, and pointing at it shows "1 warning, 1.3 available"

#### Scenario: Waiting its turn

- **WHEN** two addons are updated and the first is being installed
- **THEN** the second still shows its progress, and each shows its status once it is done

### Requirement: Patch names

Pointing at an installed addon's game version SHALL show the name of each patch in it that has one. A patch without a name of its own SHALL have the name of its `major.minor` patch, else of its expansion.

#### Scenario: Two versions

- **WHEN** an addon's game version is `11.0.2, 3.4.3` and the user points at it
- **THEN** "The War Within" and "Wrath of the Lich King" are shown, each with its version

#### Scenario: Not known

- **WHEN** an addon's game version is `99.0.0` and the user points at it
- **THEN** nothing is shown

### Requirement: Starring from the table

Clicking an installed addon's star SHALL add it to the user catalogue, or remove it when it is there.

#### Scenario: Clicked twice

- **WHEN** the user clicks `☆` on an addon, then clicks it again
- **THEN** it shows `★` and is in the user catalogue, then shows `☆` and is not

#### Scenario: No match

- **WHEN** an addon has no match in the catalogue
- **THEN** its star is blank and clicking there changes nothing

### Requirement: Finding similar addons

One selected addon SHALL have "Find similar" in its context menu. It SHALL open the search tab, searched for the addon's label.

#### Scenario: Find similar

- **WHEN** the user chooses "Find similar" on an addon labelled `Bagnon`
- **THEN** the search tab is shown with `Bagnon` in its search box

### Requirement: Starting without an addons dir

While there is no addons dir, the installed tab SHALL show a message saying to add one with "File > New addons directory".

#### Scenario: First start

- **WHEN** strongbox starts with no addons dirs, and the user adds one
- **THEN** the message is shown, and then is not

## MODIFIED Requirements

### Requirement: Installed tab columns

The installed tab SHALL offer columns for source, name, description, tags, created date, updated date, size, installed version, available version, combined version, game version, status and starred. The columns shown and their order SHALL follow the `ui-selected-columns` preference; unknown column names in it SHALL be ignored. The combined version SHALL show the available version when an update exists, otherwise the installed version, prefixed with `(ignored)` or `(pinned)` where applicable. The size SHALL be the total size of the files in the addon's directories, in the largest unit that gives a value of one or more, to at most one decimal place. The game version SHALL be the versions declared by the `.toc` file used for the addons dir's game track, or, when none suits it, every valid version the primary directory's `.toc` files declare. The status is described in `bw/table-cells`. The strongbox 7 column name `uber-button` SHALL select it. Starred SHALL be `★` for an addon in the user catalogue, `☆` for another that is matched to the catalogue, and blank otherwise.

#### Scenario: Pinned display

- **WHEN** an addon is pinned at 1.2.3
- **THEN** its combined version shows `(pinned) 1.2.3`

#### Scenario: Warnings

- **WHEN** the log has two warnings about an addon and `ui-selected-columns` has `uber-button`
- **THEN** its status column is shown with `⚠ 2`

#### Scenario: Size of a bundle

- **WHEN** an addon has two directories holding files of 1 MiB and 2 MiB
- **THEN** its size shows as 3 MiB

#### Scenario: Size between units

- **WHEN** an addon's files total 1,572,864 bytes
- **THEN** its size shows as 1.5 MiB

#### Scenario: No suitable .toc

- **WHEN** a strict retail addons dir holds an addon whose only `.toc` declares interface version 11507
- **THEN** its game version shows `1.15.7`

#### Scenario: Unusable interface version

- **WHEN** an addon's only `.toc` declares interface version `00000`
- **THEN** its game version is blank

### Requirement: Context menus

Right-clicking selected rows SHALL offer the services applicable to the selection, disabled when not applicable:

| selection | services |
|---|---|
| one addons dir | Select, Set game track, Set strictness, Browse, Remove |
| one or more addons | Check for updates, Update, Re-install, Pin, Unpin, Ignore, Stop ignoring, Fix metadata, Star, Unstar, Uninstall |
| exactly one addon | additionally Releases, Switch source, Find similar |
| one or more catalogue addons | Install, Star, Unstar |

Update SHALL be enabled only when a selected addon is updateable. Pin, Releases and Switch source SHALL be disabled for ignored addons. Uninstall SHALL be disabled when every selected addon is ignored. Switch source SHALL be disabled when the addon has fewer than two sources. Unpin SHALL be enabled only when a selected addon is pinned, Stop ignoring only when a selected addon is ignored, Fix metadata only when a selected addon has an invalid nfo file, and Unstar only when a selected addon is in the user catalogue. Browse SHALL open the addons dir in the desktop's file manager.

#### Scenario: Update disabled

- **WHEN** the user right-clicks an addon with no update
- **THEN** "Update" is shown disabled

#### Scenario: Ignored addon

- **WHEN** the user right-clicks an ignored addon
- **THEN** "Stop ignoring" is enabled and "Pin", "Uninstall" and "Update" are disabled

#### Scenario: Invalid nfo file

- **WHEN** the user right-clicks an addon whose nfo file is invalid
- **THEN** "Fix metadata" is enabled

#### Scenario: Valid nfo file

- **WHEN** the user right-clicks an addon whose nfo file is valid or absent
- **THEN** "Fix metadata" is disabled
