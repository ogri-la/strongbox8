# Spec Delta

## MODIFIED Requirements

### Requirement: Context menus

Right-clicking selected rows SHALL offer the services applicable to the selection, disabled when not applicable:

| selection | services |
|---|---|
| one addons dir | Select, Set game track, Set strictness, Browse, Remove |
| one or more addons | Check for updates, Update, Re-install, Pin, Unpin, Ignore, Stop ignoring, Fix metadata, Star, Uninstall |
| exactly one addon | additionally Releases, Switch source |
| one or more catalogue addons | Install, Star, Unstar |

Update SHALL be enabled only when a selected addon is updateable. Pin, Releases and Switch source SHALL be disabled for ignored addons. Uninstall SHALL be disabled when every selected addon is ignored. Switch source SHALL be disabled when the addon has fewer than two sources. Unpin SHALL be enabled only when a selected addon is pinned, Stop ignoring only when a selected addon is ignored, and Fix metadata only when a selected addon has an invalid nfo file. Browse SHALL open the addons dir in the desktop's file manager.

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

### Requirement: Installed tab columns

The installed tab SHALL offer columns for source, name, description, tags, created date, updated date, size, installed version, available version, combined version and game version. The columns shown SHALL follow the `ui-selected-columns` preference; unknown column names in it SHALL be ignored. The combined version SHALL show the available version when an update exists, otherwise the installed version, prefixed with `(ignored)` or `(pinned)` where applicable. The size SHALL be the total size of the files in the addon's directories, in the largest unit that gives a value of one or more, to at most one decimal place. The game version SHALL be the versions declared by the `.toc` file used for the addons dir's game track, or, when none suits it, every valid version the primary directory's `.toc` files declare.

#### Scenario: Pinned display

- **WHEN** an addon is pinned at 1.2.3
- **THEN** its combined version shows `(pinned) 1.2.3`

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

## ADDED Requirements

### Requirement: Numbers, sizes and dates sort by value

On the installed and search tabs the downloads, size, created date and updated date columns SHALL sort by value, as defined by `bw/table-sorting`.

#### Scenario: Sort search results by downloads

- **WHEN** the search tab shows addons with 11816, 23 and 2824 downloads and the user sorts by downloads
- **THEN** they are ordered 23, 2824, 11816

### Requirement: Users are told about metadata, not nfo files

Menus and dialogs SHALL say "metadata" and SHALL NOT mention nfo files. Log messages at INFO level and above SHALL say "nfo (metadata)" where they mention nfo files or data.

#### Scenario: Dialog

- **WHEN** an install is refused because it would overwrite an addon whose nfo file is invalid
- **THEN** the dialog names the addon, says its metadata is damaged and names "Fix metadata" as the way to repair it
- **AND** the dialog does not contain "nfo"

#### Scenario: Log

- **WHEN** an addons dir is loaded with an addon whose nfo file is invalid
- **THEN** the WARN message contains "nfo (metadata)" and names the file
