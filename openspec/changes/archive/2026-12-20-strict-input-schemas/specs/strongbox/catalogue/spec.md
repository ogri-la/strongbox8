## MODIFIED Requirements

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
