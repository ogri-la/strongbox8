## MODIFIED Requirements

### Requirement: Invalid nfo files are reported, not deleted

An nfo file that is not valid JSON, or that matches none of the nfo shapes as validated on read, SHALL be logged at WARN level naming the file. When addons are loaded its contents SHALL be treated as absent, and the addon owning the directory SHALL be ignored implicitly, with the reason "its nfo file is invalid" naming the file. Strongbox SHALL leave the file unchanged and SHALL NOT delete it. Installing over its addon SHALL be refused with an error naming the file, even from a zip the user chose. Stopping ignoring its addon SHALL fail with an error naming the file. Removing, ignoring and pinning its addon SHALL be refused as for any ignored addon.

#### Scenario: Corrupt nfo

- **WHEN** `EveryAddon/.strongbox.json` contains `{}`
- **THEN** EveryAddon loads from its `.toc` data alone
- **AND** EveryAddon is ignored, the reason naming the nfo file
- **AND** the file still exists

#### Scenario: Edited nfo with an unknown source

- **WHEN** `EveryAddon/.strongbox.json` was edited to have source `example`
- **THEN** EveryAddon is ignored, the reason naming the nfo file
- **AND** no request is made for it

#### Scenario: Zip installed over an invalid nfo

- **WHEN** `EveryAddon/.strongbox.json` is invalid and the user installs a zip containing `EveryAddon/`
- **THEN** the install is refused with an error naming the nfo file
- **AND** the nfo file is unchanged

## ADDED Requirements

### Requirement: nfo data is validated on read as on write

nfo data read from disk SHALL be validated with the schema used to write it. Every object SHALL be exactly one of:

- a full nfo object;
- a grouping-only nfo object;
- an ignore-only nfo object;
- a legacy-host nfo object (see the next requirement).

Each object SHALL have only the keys its shape lists, and SHALL meet these rules:

| key | rule |
|---|---|
| `source` | a supported host |
| `source-id` | matches its source's grammar |
| `installed-game-track` | a known game track |
| `group-id` | 1 to 1024 characters, no control characters |
| `name` | at most 128 characters, no control characters |
| `installed-version` | at most 128 characters, no control characters |
| `pinned-version` | at most 128 characters, no control characters |
| `source-map-list` | each entry's `source` is a supported host or a host that no longer exists, and its `source-id` matches that source's grammar |

Source map entries for hosts that no longer exist SHALL be dropped when read.

#### Scenario: Unknown key

- **WHEN** an nfo object has the key `exec`
- **THEN** the nfo file is invalid

#### Scenario: Source ID that fails its grammar

- **WHEN** an nfo object has source `github` and source ID `a/b/../../c`
- **THEN** the nfo file is invalid

#### Scenario: Legacy entry in a source map list

- **WHEN** a full nfo object's source is `wowinterface` and its source map list holds `curseforge` 15418 and `wowinterface` 25324
- **THEN** the addon's source map list is only `wowinterface` 25324

### Requirement: nfo objects for hosts that no longer exist

An nfo object whose `source` is `curseforge`, `tukui`, `tukui-classic`, `tukui-classic-tbc` or `tukui-classic-wotlk` SHALL be read as a legacy-host nfo object when it has the keys of a full nfo object and its `source-id` is an integer. Its `group-id`, `primary?`, `ignore?` and `pinned-version` SHALL be used as for a full nfo object; its source SHALL NOT be used to find updates.

When strongbox writes an nfo file holding legacy-host objects, each SHALL be written as a grouping-only object keeping its `group-id`, `primary?`, `ignore?` and `pinned-version`. Strongbox SHALL NOT write a legacy-host object.

#### Scenario: CurseForge addon

- **WHEN** `BeQuiet/.strongbox.json` is a CurseForge nfo object with source ID 102609
- **THEN** BeQuiet loads, grouped by its group ID, and is ignored

#### Scenario: Legacy entry beneath a current one

- **WHEN** `AutoRepair/.strongbox.json` holds a CurseForge object followed by a WoWInterface object
- **THEN** AutoRepair is described by the WoWInterface object and is not ignored for being legacy

#### Scenario: Migrated on write

- **WHEN** the user stops ignoring a CurseForge addon
- **THEN** its nfo file holds a grouping-only object with the same group ID and `ignore?` false
- **AND** the file passes write validation
