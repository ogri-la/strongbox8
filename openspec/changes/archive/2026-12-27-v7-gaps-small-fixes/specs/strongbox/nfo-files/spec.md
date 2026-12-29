# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
