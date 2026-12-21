# strongbox/input-validation Specification

## Purpose
Defines the shapes strongbox accepts for source IDs, URLs, text and addon directory names from any input, so values that later become URLs, paths or displayed text are checked once, at the boundary.

## Requirements

### Requirement: Source IDs have a grammar per source

A source ID SHALL match its source's grammar:

| source | grammar |
|---|---|
| `github` | `owner/repo`: the owner is 1 to 39 letters, digits or hyphens, not starting with a hyphen; the repository is 1 to 100 letters, digits, `.`, `_` or `-`, and is neither `.` nor `..` |
| `gitlab` | two or three `/`-separated segments, each 1 to 255 letters, digits, `_`, `.` or `-`, not starting with `-` or `.` |
| `wowinterface` | a positive integer, at most 10 digits |

The grammar SHALL be checked wherever a source ID is accepted: catalogue and user catalogue entries, nfo data, `.toc` values, URLs given by the user and host responses. A source ID that fails SHALL make the value carrying it invalid, as each of those inputs defines. No request SHALL be made for an addon whose source ID fails.

#### Scenario: Path traversal in a GitHub ID

- **WHEN** a catalogue entry has source `github` and source ID `../../user`
- **THEN** the entry is discarded

#### Scenario: Percent-encoded query in a .toc

- **WHEN** a `.toc` has `## X-Github: https://github.com/owner/repo%3Fx=1`
- **THEN** no GitHub source is taken from it

#### Scenario: Non-numeric WoWInterface ID

- **WHEN** nfo data has source `wowinterface` and source ID `12&x=1`
- **THEN** the nfo data is invalid

#### Scenario: Addon described by a host's response

- **WHEN** GitLab describes a project whose `path_with_namespace` is `woblight/../x`
- **THEN** the addon is not found, and no catalogue entry is made from the response

### Requirement: URLs taken from input

A URL taken from input, meaning catalogue entries, `.toc` values, the URL a user gives to import an addon and catalogue location sources, SHALL be absolute and use HTTPS. A URL without a scheme SHALL be read as HTTPS. A URL using `http` whose host is one strongbox knows SHALL be converted to `https`. A URL with user information, a port, or an IP address as its host SHALL be refused. A URL's query and fragment SHALL be removed. Path segments SHALL be checked after percent-decoding. URLs strongbox builds itself SHALL NOT be changed by these rules.

#### Scenario: Plain HTTP on a known host

- **WHEN** the user imports `http://github.com/owner/repo`
- **THEN** it is read as `https://github.com/owner/repo`

#### Scenario: Plain HTTP on another host

- **WHEN** a catalogue location's source is `http://example.org/c.json`
- **THEN** the location is discarded

#### Scenario: Query and fragment removed

- **WHEN** the user imports `https://github.com/owner/repo?tab=readme#install`
- **THEN** it is read as `https://github.com/owner/repo`

#### Scenario: User information

- **WHEN** the user imports `https://user@github.com/owner/repo`
- **THEN** the URL is refused

### Requirement: Text is valid UTF-8

Text strongbox reads SHALL be valid UTF-8. Each run of invalid bytes in `.toc` contents SHALL be replaced with one U+FFFD when the file is read.

#### Scenario: Latin-1 in a .toc

- **WHEN** a `.toc` has `## Notes: caf` followed by the byte `0xE9`
- **THEN** the addon's notes are `caf�`

### Requirement: Addons directories are absolute paths

An addons directory the user adds SHALL be an absolute path to an existing directory. A relative path SHALL be refused, even when it names a directory from the working directory. The root of a filesystem, such as `/` or `C:\`, SHALL be refused.

#### Scenario: Relative path

- **WHEN** the user adds the addons directory `AddOns`
- **THEN** it is refused, naming the path

#### Scenario: Filesystem root

- **WHEN** the user adds the addons directory `/`
- **THEN** it is refused, naming the path

### Requirement: Addon directory names are valid

An addon directory whose name is not valid UTF-8 or contains a control character SHALL be skipped when addons are loaded, with a WARN naming the addons dir. It SHALL NOT be renamed, changed or removed.

#### Scenario: Invalid directory name

- **WHEN** the addons dir has a directory whose name holds the byte `0xFF`
- **THEN** it is not loaded, a WARN is logged, and the directory is unchanged
