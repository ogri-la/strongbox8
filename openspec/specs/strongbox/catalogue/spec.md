# strongbox/catalogue Specification

## Purpose

Downloads, keeps fresh and loads the catalogue of known addons that installed addons are matched against and that the user searches and installs from.

## Requirements

### Requirement: Catalogue locations

A catalogue location SHALL have a name, a label and an absolute `https` source URL. The default catalogue locations SHALL be, in order:

| name | label |
|---|---|
| short | Short (default) |
| full | Full |
| wowinterface | WoWInterface |
| github | GitHub |

each with source `https://raw.githubusercontent.com/ogri-la/strongbox-catalogue/master/<name>-catalogue.json`. The first location SHALL be the default.

#### Scenario: Default list

- **WHEN** strongbox starts with default settings
- **THEN** the catalogue locations are short, full, wowinterface and github, and short is selected

### Requirement: Switching catalogue

The user SHALL be able to select any catalogue location. Selecting one SHALL save the settings, load that catalogue (downloading it when needed), and re-match installed addons against it.

#### Scenario: Switch to full

- **WHEN** the user selects the full catalogue
- **THEN** the search tab lists the full catalogue's addons
- **AND** the settings file records `full` as the selected catalogue

### Requirement: Catalogue freshness

The selected catalogue SHALL be stored locally as `<name>-catalogue.json` in the data directory. It SHALL be downloaded when no local copy exists, or when the local copy is older than one hour at refresh time, unless its host says it has not changed. A failed download SHALL leave any existing local copy unchanged and SHALL NOT leave a partial or empty file behind. A failure SHALL be logged at WARN level with the host's response, and the existing local copy SHALL still be used.

#### Scenario: Fresh copy reused

- **WHEN** the local catalogue was downloaded ten minutes ago and the user refreshes
- **THEN** the catalogue is not downloaded again

#### Scenario: Stale copy refreshed

- **WHEN** the local catalogue is two hours old and the user refreshes
- **THEN** its host is asked for it, and it is downloaded again when it has changed

#### Scenario: Server error keeps the old copy

- **WHEN** the catalogue host responds with HTTP 500
- **THEN** the previous local catalogue is unchanged and used
- **AND** a WARN reports the failure

#### Scenario: Server error with no copy

- **WHEN** no local catalogue exists and the host responds with HTTP 500
- **THEN** no catalogue file is created
- **AND** installed addons are still shown, unmatched

### Requirement: Corrupt catalogues are downloaded again

When the local catalogue cannot be parsed or fails validation, it SHALL be deleted and downloaded once more. When the new copy is also unusable, the selected catalogue SHALL NOT be loaded, an ERROR SHALL be logged, and strongbox SHALL keep running. The user catalogue's addons SHALL still be listed and matched.

#### Scenario: Empty local file

- **WHEN** the local catalogue file is empty and the host serves a valid catalogue
- **THEN** the valid catalogue is loaded

#### Scenario: Bad twice

- **WHEN** the local catalogue is corrupt and the host also serves corrupt data
- **THEN** none of the selected catalogue's addons are loaded and strongbox does not crash

### Requirement: Catalogue validation

A catalogue SHALL be a JSON object with `spec.version` 2, a `datestamp`, a `total`, and an `addon-summary-list`. `total` SHALL equal the number of entries. Each entry SHALL have `url`, `name`, `label`, `updated-date`, `source`, `source-id` and `game-track-list`, and MAY have `description`, `created-date`, `download-count` and `tag-list`, matching what the strongbox catalogue builder writes. An absent `download-count` SHALL be read as 0 and an absent `tag-list` as empty. Game track values that are not supported game tracks SHALL be removed from `game-track-list` with a DEBUG log. Entries from curseforge and tukui SHALL be discarded. Descriptions longer than 255 characters SHALL be truncated to 255.

Each entry's fields SHALL also meet these rules:

| field | rule |
|---|---|
| `source` | a supported host: `github`, `gitlab` or `wowinterface` |
| `source-id` | matches its source's grammar (see `strongbox/input-validation`) |
| `url` | at most 255 characters; a URL taken from input (see `strongbox/input-validation`) on its source's web host (`github.com`, `www.github.com`, `gitlab.com`, `www.gitlab.com`, `www.wowinterface.com` or `wowinterface.com`) that names the same addon as `source-id`, compared case-insensitively, as both GitHub and GitLab paths are |
| `name` | 1 to 128 characters, no whitespace or control characters |
| `label` | 1 to 128 characters, no control characters |
| `description` | no control characters other than tab, line feed and carriage return |
| `tag-list` | at most 32 tags, each 1 to 64 characters with no control characters |

An entry that fails validation SHALL be discarded with a DEBUG log, leaving the rest.

An addon SHALL be identified by its source and source ID. GitHub and GitLab source IDs SHALL be compared case-insensitively, wherever addons are compared: in the catalogue, between catalogues, and when matching installed addons. Of two entries for the same addon, the first SHALL be kept.

#### Scenario: Source ID in another case

- **WHEN** a catalogue has entries for github `owner/repo` and github `Owner/Repo`
- **THEN** only the first entry is kept

#### Scenario: Total mismatch

- **WHEN** a catalogue's `total` is 5 and it lists 4 addons
- **THEN** the catalogue fails validation

#### Scenario: Optional fields absent

- **WHEN** an entry has no `tag-list` and no `download-count`
- **THEN** the entry is loaded with no tags and 0 downloads

#### Scenario: Forever and mists game tracks

- **WHEN** an entry's `game-track-list` is `["forever", "classic-mists"]`
- **THEN** the entry supports forever and classic-mists

#### Scenario: Long description

- **WHEN** an entry's description is 300 characters
- **THEN** the loaded description is its first 255 characters

#### Scenario: URL names another addon

- **WHEN** an entry has source `github`, source ID `owner/repo` and url `https://github.com/other/repo`
- **THEN** the entry is discarded

#### Scenario: URL on another host

- **WHEN** an entry has source `wowinterface` and url `https://example.org/downloads/info123`
- **THEN** the entry is discarded

#### Scenario: Unknown source

- **WHEN** an entry has source `example`
- **THEN** the entry is discarded

#### Scenario: Control character in a label

- **WHEN** an entry's label contains the character U+0007
- **THEN** the entry is discarded

#### Scenario: Tabs in a description

- **WHEN** an entry's description starts with four tab characters
- **THEN** the entry is loaded with its description unchanged

#### Scenario: Real catalogue

- **WHEN** the full catalogue published by the strongbox catalogue builder is read
- **THEN** no entry is discarded by these rules

### Requirement: The user catalogue and the selected catalogue are combined by whole entries

The loaded catalogue SHALL contain every entry of the selected catalogue and every entry of the user catalogue, keyed by source and source ID. Where both have an entry for the same key, the selected catalogue's entry SHALL be used whole, and the user catalogue's entry SHALL NOT contribute any field to it. An entry's fields SHALL always come from a single catalogue.

#### Scenario: User-only addon searchable

- **WHEN** the user catalogue holds an addon absent from the selected catalogue
- **THEN** that addon can be found in search and matched to installed addons

#### Scenario: Selected catalogue entry wins whole

- **WHEN** the user catalogue's entry for github `a/b` has a description and the selected catalogue's entry for github `a/b` has none
- **THEN** the loaded entry for github `a/b` has no description

### Requirement: Clearing catalogues

The user SHALL be able to delete every downloaded catalogue from the data directory. The user catalogue SHALL NOT be deleted. The catalogue already loaded SHALL stay loaded until the next refresh, which downloads it again.

#### Scenario: Cleared

- **WHEN** the short and full catalogues have been downloaded and the user clears catalogues
- **THEN** neither file exists, the user catalogue is unchanged, and the search tab still lists addons
