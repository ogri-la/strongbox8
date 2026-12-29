# strongbox/nfo-files Specification

## Purpose

Defines the `.strongbox.json` file strongbox keeps in each addon directory it installs, so strongbox 7 and strongbox 8 can both read what the other wrote.

## Requirements

### Requirement: nfo file shape

The nfo file SHALL be `.strongbox.json` in an addon directory. It SHALL hold either one nfo object, or a JSON array of nfo objects when several addons share the directory, ordered oldest first. A full nfo object SHALL have these keys:

| key | type |
|---|---|
| `installed-version` | string |
| `name` | string |
| `group-id` | string |
| `primary?` | boolean |
| `source` | string |
| `source-id` | string or integer |
| `installed-game-track` | one of the supported game tracks |
| `source-map-list` | list of `{source, source-id}` |
| `ignore?` | optional boolean |
| `pinned-version` | optional string |

A grouping-only nfo object (for an addon installed from a zip file) SHALL have only `group-id` and `primary?`, plus optional `ignore?` and `pinned-version`. An ignore-only nfo object SHALL have only `ignore?`.

#### Scenario: Read an integer source ID

- **WHEN** an nfo file has `"source-id": 321`
- **THEN** the addon's source ID is `321`

#### Scenario: Read a v1 nfo

- **WHEN** an nfo object has `source` and `source-id` but no `source-map-list`
- **THEN** its source map list is that source and source ID

### Requirement: nfo files are written so strongbox 7 can read them

Strongbox 8 SHALL write a single nfo object, not an array, when one addon owns the directory, and an array only when more than one addon shares it. It SHALL write only the keys listed in the nfo file shape, SHALL write `installed-game-track` only with a supported game track, and SHALL validate nfo data before writing. Invalid nfo data SHALL NOT be written, and SHALL be reported as a program error at ERROR level.

#### Scenario: Single addon writes an object

- **WHEN** EveryAddon is installed into an empty addons dir
- **THEN** `EveryAddon/.strongbox.json` contains a JSON object

#### Scenario: Shared directory writes an array

- **WHEN** EveryOtherAddon is installed and replaces `EveryAddon-BundledAddon/` belonging to EveryAddon
- **THEN** `EveryAddon-BundledAddon/.strongbox.json` contains an array of two objects, EveryOtherAddon's last

#### Scenario: Strongbox 8 pre-release array of one

- **WHEN** an nfo file holds an array containing one nfo object
- **THEN** it is read as one addon owning the directory, not as a shared directory
- **AND** the next write stores a single object

### Requirement: Invalid nfo files are reported, not deleted

An nfo file that is not valid JSON, or that matches none of the nfo shapes as validated on read, SHALL be logged at WARN level naming the file. When addons are loaded its contents SHALL be treated as absent, and the addon owning the directory SHALL be ignored implicitly, with the reason "its nfo file is invalid" naming the file. Strongbox SHALL leave the file unchanged and SHALL NOT delete it, unless the user chooses "Fix metadata". Installing over its addon SHALL be refused with an error naming the addon, even from a zip the user chose. Stopping ignoring its addon SHALL fail with an error naming the addon. Both errors SHALL name "Fix metadata" as the way to repair it. Removing, ignoring and pinning its addon SHALL be refused as for any ignored addon.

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
- **THEN** the install is refused with an error naming EveryAddon and "Fix metadata"
- **AND** the nfo file is unchanged

#### Scenario: Stop ignoring an addon with an invalid nfo

- **WHEN** `EveryAddon/.strongbox.json` is invalid and the user stops ignoring EveryAddon
- **THEN** it fails with an error naming EveryAddon and "Fix metadata"
- **AND** EveryAddon is still ignored and the nfo file is unchanged

### Requirement: Shared directories keep a stack of owners

When an installed addon claims a directory that another addon's nfo data already claims, its nfo object SHALL be appended to that directory's nfo data, replacing any earlier entry with the same group ID, and the user SHALL be told which addon replaced which directory, in the form `"<new name>" (<new version>) replaced directory "<dir>" of addon "<old name>" (<old version>)`. The last entry SHALL describe the directory.

#### Scenario: Replacement message

- **WHEN** everyotheraddon 5.6.7 replaces `EveryAddon-BundledAddon` of everyaddon 0.1.2
- **THEN** the user is told `"everyotheraddon" (5.6.7) replaced directory "EveryAddon-BundledAddon" of addon "everyaddon" (0.1.2)`

#### Scenario: Reinstall does not stack

- **WHEN** an addon is installed twice into the same directory
- **THEN** that directory's nfo data holds one entry for it

### Requirement: Ignore flag editing

Setting ignore SHALL write `ignore?: true` into the nfo data of every directory of the addon, creating ignore-only nfo files where none exist. Clearing ignore SHALL remove the `ignore?` key; when the addon is also implicitly ignored it SHALL instead write `ignore?: false`. An nfo file left with no keys SHALL be deleted. When an implicitly ignored directory's nfo data is only `ignore?: false`, ignoring it again SHALL delete the nfo file so it reverts to implicitly ignored.

#### Scenario: Ignore an unmanaged addon

- **WHEN** the user ignores an addon with no nfo file
- **THEN** its directory gets an nfo file containing only `{"ignore?": true}`

#### Scenario: Stop ignoring a git checkout

- **WHEN** the user stops ignoring an addon whose directory contains `.git/`
- **THEN** its nfo data has `ignore?: false` and the addon is no longer ignored

#### Scenario: Stop ignoring removes empty nfo

- **WHEN** the user stops ignoring an addon whose nfo file is only `{"ignore?": true}`
- **THEN** the nfo file is deleted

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

### Requirement: Invalid nfo files are deleted when the user asks

The user SHALL be able to choose "Fix metadata" for one or several addons with an invalid nfo file. Each invalid nfo file in the addon's directories SHALL be deleted, and no copy SHALL be left in its place. A valid nfo file SHALL NOT be changed. The addons SHALL then be loaded again, matched with the catalogue and checked for updates, as addons strongbox did not install.

#### Scenario: Fixed

- **WHEN** `EveryAddon/.strongbox.json` contains `{}` and the user chooses "Fix metadata" for EveryAddon
- **THEN** the file no longer exists and no other file is added to `EveryAddon/`
- **AND** EveryAddon is not ignored

#### Scenario: Only invalid files are deleted

- **WHEN** EveryAddon has an invalid nfo file, EveryOtherAddon has a valid one, and the user chooses "Fix metadata" for both
- **THEN** only EveryAddon's nfo file is deleted

#### Scenario: Repaired by another program

- **WHEN** the nfo file has become valid since the addon was loaded and the user chooses "Fix metadata"
- **THEN** the file is unchanged and the addon is loaded with its nfo data

#### Scenario: Still ignored for another reason

- **WHEN** the addon's directory is under version control and the user chooses "Fix metadata"
- **THEN** the invalid nfo file is deleted and the addon is still ignored
