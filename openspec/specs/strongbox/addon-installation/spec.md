# strongbox/addon-installation Specification

## Purpose

Installs addons into the selected addons dir from the catalogue, from a host URL or from a local zip file, without damaging addons the user has protected or other addons sharing directories.

## Requirements

### Requirement: Install from the catalogue

The user SHALL be able to install one or several catalogue addons into the selected available addons dir. Each SHALL be expanded into its updates, the update for the addons dir's game track and strictness chosen, downloaded and installed. When no update qualifies, nothing SHALL be installed for that addon and the user SHALL be told which game tracks were searched. A failure for one addon SHALL NOT stop the others. Installing SHALL switch to the installed tab, where installed addons appear as they complete. An addon already installed and matched to the same catalogue addon SHALL be updated rather than installed alongside.

#### Scenario: Install one

- **WHEN** the user installs EveryAddon from the search tab into a retail addons dir
- **THEN** `EveryAddon/` exists in the addons dir with a full nfo file
- **AND** the installed tab shows EveryAddon

#### Scenario: No addons dir

- **WHEN** the user installs a catalogue addon and no available addons dir exists
- **THEN** nothing is downloaded and the user is told to add an addons dir

#### Scenario: Unsupported source

- **WHEN** a catalogue addon's source is `gitplex`
- **THEN** nothing is installed and the user is told the source is unsupported

### Requirement: Install from a URL

The user SHALL be able to install an addon by giving a GitHub, GitLab or WoWInterface URL. The addon SHALL be found at its host, its update chosen for the selected addons dir's game track and strictness, and verified to be a valid addon zip before anything is changed. On success the addon SHALL be added to the user catalogue and installed. A URL for curseforge or tukui, an unrecognised URL, or an addon that cannot be found SHALL install nothing, add nothing to the user catalogue, and tell the user what URL forms are accepted.

#### Scenario: GitHub URL

- **WHEN** the user gives `https://github.com/Aviana/HealComm`
- **THEN** HealComm is installed and added to the user catalogue

#### Scenario: Case-insensitive repository

- **WHEN** the user gives `https://github.com/aviana/healcomm`
- **THEN** the user catalogue entry's source ID is `Aviana/HealComm`

#### Scenario: Curseforge URL

- **WHEN** the user gives a curseforge URL
- **THEN** nothing is installed or added to the user catalogue

#### Scenario: GitHub repository without releases

- **WHEN** the repository has no published releases with zip assets
- **THEN** nothing is installed and the user is told no release was found

#### Scenario: No release for a strict addons dir

- **WHEN** the addon only has releases for other game tracks and the addons dir is strict
- **THEN** nothing is installed or added to the user catalogue

### Requirement: Install from a zip file

The user SHALL be able to install one or several local zip files into the selected available addons dir. Each SHALL get a group ID of the zip's file name, without its extension and without anything from the first `--` onwards, followed by `-` and eight random hexadecimal characters. Its primary directory SHALL be chosen as for any install, and each of its directories SHALL get a grouping-only nfo object. Installing a zip over an ignored or pinned addon SHALL be allowed, keeping it ignored and removing its pin. An addon installed from a zip SHALL later be matched and updated like any other.

#### Scenario: Group ID from file name

- **WHEN** the user installs `/downloads/everyaddon--1-2-3.zip`
- **THEN** the group ID is `everyaddon-` followed by eight hexadecimal characters

#### Scenario: Then updated from the catalogue

- **WHEN** an addon installed from a zip matches a catalogue addon with a newer update
- **THEN** it is offered the update, and updating writes a full nfo object

#### Scenario: Over an ignored addon

- **WHEN** the user installs a zip whose directory belongs to an ignored addon
- **THEN** the zip is installed and the addon remains ignored

### Requirement: Zip validation

Before installing, a zip SHALL be refused, with the reason given to the user, when:

- it cannot be opened;
- it contains any top-level file;
- it contains no top-level directory;
- a top-level directory has no `.toc` file directly inside it;
- any entry would extract outside the addons dir;
- the sum of its entries' declared unpacked sizes is over 1 GiB;
- it has more than 50,000 entries;
- an entry's path has more than 32 segments, an empty segment, or a segment longer than 255 bytes;
- an entry's name is not valid UTF-8, or contains a control character or any of `<`, `>`, `:`, `"`, `|`, `?`, `*`;
- a path segment is a reserved Windows device name (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM1`–`COM9`, `LPT1`–`LPT9`, and `COM` or `LPT` with `¹`, `²` or `³`, in any case, with or without an extension or trailing spaces), or ends in a dot or a space;
- two entries' paths, or the directories they pass through, differ only by case.

At most three offending names SHALL be listed. A downloaded zip that is refused SHALL be deleted. A local zip chosen by the user SHALL NOT be deleted. An entry that unpacks to more bytes than it declares SHALL stop the extraction with an error.

#### Scenario: Top-level file

- **WHEN** a zip contains only `empty.txt`
- **THEN** it is refused because it contains top-level files

#### Scenario: Non-addon directory

- **WHEN** a zip contains `EveryAddon/EveryAddon.toc` and `__MACOS/`
- **THEN** it is refused, naming `__MACOS`

#### Scenario: Truncated download

- **WHEN** a downloaded zip is truncated
- **THEN** nothing is extracted and the downloaded file is deleted

#### Scenario: Path traversal

- **WHEN** a zip contains `EveryAddon/../../evil.lua`
- **THEN** it is refused and nothing is extracted

#### Scenario: Declared size too large

- **WHEN** a 1 MiB zip's entries declare 2 GiB unpacked
- **THEN** it is refused before anything is extracted

#### Scenario: Windows device name

- **WHEN** a zip contains `EveryAddon/EveryAddon.toc` and `EveryAddon/con.lua`
- **THEN** it is refused, naming `EveryAddon/con.lua`

#### Scenario: Alternate data stream

- **WHEN** a zip contains `EveryAddon/EveryAddon.lua:hidden`
- **THEN** it is refused

#### Scenario: Paths differing by case

- **WHEN** a zip contains `EveryAddon/Media/a.tga` and `EveryAddon/media/a.tga`
- **THEN** it is refused, naming `EveryAddon/Media` and `EveryAddon/media`

#### Scenario: Entry larger than declared

- **WHEN** a zip entry declares 10 bytes and unpacks to more
- **THEN** the extraction stops with an error

### Requirement: Protected addons are not overwritten

An install from the catalogue or a URL SHALL be refused when the zip's top-level directories include a directory of an ignored addon or of a pinned addon. The refusal SHALL name the reason. Nothing SHALL be changed.

#### Scenario: Overwriting an ignored bundled addon

- **WHEN** a zip contains `EveryAddon-BundledAddon/`, which belongs to an ignored addon
- **THEN** the install is refused and both directories are unchanged

#### Scenario: Overwriting a pinned addon

- **WHEN** a zip's directory belongs to a pinned addon
- **THEN** the install is refused

### Requirement: Installation order

An install SHALL, in order: uninstall the previous version of the addon being installed; uninstall every other non-ignored addon whose directories are all among the zip's top-level directories; extract the zip into the addons dir; write nfo data into every top-level directory. The directory whose name is the shortest and a prefix of every other top-level directory SHALL be marked primary; when there is none, no directory SHALL be primary. Installs into one addons dir SHALL NOT run concurrently with other installs or removals in that addons dir.

#### Scenario: Obsolete bundled directory removed on upgrade

- **WHEN** version 0.1.2 installed `EveryAddon/` and `EveryAddon-BundledAddon/`, and version 1.2.3 contains only `EveryAddon/`
- **THEN** after updating, `EveryAddon-BundledAddon/` no longer exists

#### Scenario: Completely overwritten addons uninstalled

- **WHEN** addon A owns `EveryAddonOne/`, addon B owns `EveryAddonTwo/`, and addon C's zip contains `EveryAddonOne/`, `EveryAddonTwo/` and `EveryAddonThree/`
- **THEN** after installing C, A and B are no longer installed and each directory's nfo data holds only C

#### Scenario: Partial overwrite becomes shared

- **WHEN** EveryOtherAddon's zip contains `EveryOtherAddon/` and `EveryAddon-BundledAddon/`, and EveryAddon owns `EveryAddon/` and `EveryAddon-BundledAddon/`
- **THEN** `EveryAddon-BundledAddon/` is shared by both addons

#### Scenario: Primary directory

- **WHEN** a zip contains `HealBot/`, `HealBot_de/` and `HealBot_Tips/`
- **THEN** `HealBot/` is marked primary

#### Scenario: Unzip failure stops installation

- **WHEN** extraction fails part way
- **THEN** no nfo data is written and the user is told the install failed

### Requirement: Suspicious bundles are reported

When a zip's top-level directories fall into two or more prefix groups by their first three characters, the smallest group has three or fewer directories, and the groups are not all the same size, a WARN about the installed addon SHALL name every directory outside the largest group. Several groups of more than three directories each, such as Altoholic's `Altoholic*` and `DataStore*`, SHALL NOT be reported.

#### Scenario: Auctioneer

- **WHEN** a zip contains Auc-Advanced, Auc-Stat-Histogram, BeanCounter, Enchantrix and SlideBar
- **THEN** a WARN about the installed addon says BeanCounter, Enchantrix and SlideBar were also installed

### Requirement: Downloaded zips

Downloaded zips SHALL be saved in the addons dir as `<name>--<version>.zip`, with name and version made safe for file names. After a successful install, when `addon-zips-to-keep` is a number N, only the N most recently modified zips for that addon SHALL be kept and the rest deleted; when it is null, all SHALL be kept. Only files inside the addons dir matching that addon's zip name pattern SHALL be deleted.

#### Scenario: Keep none

- **WHEN** `addon-zips-to-keep` is 0 and an addon is installed
- **THEN** its downloaded zip is deleted after installing

#### Scenario: Keep three

- **WHEN** `addon-zips-to-keep` is 3 and five zips for EveryAddon exist after installing
- **THEN** the three newest remain
- **AND** zips for other addons are untouched

### Requirement: Extraction stays inside the addons dir with fixed modes

Extraction SHALL write only inside the addons dir and SHALL NOT follow a symbolic link, whether in the zip or already present in the addons dir, and whether it points inside or outside the addons dir. An entry whose path would pass through a symbolic link SHALL stop the extraction with an error. An install SHALL be refused before anything is removed or written when a path the zip writes passes through a symbolic link in the addons dir, needs a directory where something else exists, or writes a file over something that is not a regular file. Paths beneath a top-level directory the install removes first, such as the previous version's, SHALL NOT be checked; a directory shared with another addon is kept and SHALL be checked. An install whose nfo data could not be written, such as a version longer than nfo data allows, SHALL be refused before anything is removed. An existing file SHALL be replaced, never written through. A downloaded zip whose install is refused SHALL be deleted. Extracted files SHALL be created with mode `0o644` and directories with `0o755`, whatever the zip records.

#### Scenario: Symlink already in the addons dir

- **WHEN** `EveryAddon` in the addons dir is a symbolic link to a directory outside it, and a zip containing `EveryAddon/EveryAddon.toc` is installed
- **THEN** nothing is written outside the addons dir, nothing is removed, and the install fails with an error

#### Scenario: Link beneath a directory the zip writes

- **WHEN** the previous version of `EveryAddon` is installed, `Shared/Shared.lua` in the addons dir is a symbolic link, and a zip containing `EveryAddon/` and `Shared/Shared.lua` is installed
- **THEN** the install is refused naming `Shared/Shared.lua`, and the previous `EveryAddon` is unchanged

#### Scenario: Update changes a directory into a file

- **WHEN** the installed version has the directory `EveryAddon/Data`, and its update has the file `EveryAddon/Data`
- **THEN** the update is installed

#### Scenario: Hard link to a file outside

- **WHEN** `EveryAddon/EveryAddon.lua` in the addons dir is a hard link to a file outside it, and a zip containing that file is extracted
- **THEN** the file outside keeps its contents and mode

#### Scenario: Link inside a shared directory

- **WHEN** `Lib` is shared by `EveryAddon` and `Other`, `Lib/Media` is a symbolic link, and an update of `EveryAddon` containing `Lib/Media/a.tga` is installed
- **THEN** the install is refused and the previous version of `EveryAddon` is kept

#### Scenario: Version too long for nfo data

- **WHEN** an update of `EveryAddon` has a version of 129 characters
- **THEN** the install is refused and the previous version of `EveryAddon` is kept

#### Scenario: Symlink to another addon

- **WHEN** `EveryAddon/Media` in the addons dir is a symbolic link to `OtherAddon`, and a zip containing `EveryAddon/Media/a.tga` is extracted
- **THEN** nothing is written to `OtherAddon` and the extraction fails with an error

#### Scenario: Executable bit in the zip

- **WHEN** a zip records `EveryAddon/run.sh` with mode `0o777`
- **THEN** the extracted `EveryAddon/run.sh` has mode `0o644`

#### Scenario: Existing file and directory modes

- **WHEN** `EveryAddon` exists with mode `0o700` and `EveryAddon/EveryAddon.toc` with mode `0o600`, and a zip containing both is extracted
- **THEN** `EveryAddon` has mode `0o755` and `EveryAddon/EveryAddon.toc` has mode `0o644`

### Requirement: Clearing downloaded zips

The user SHALL be able to delete every downloaded zip in the selected addons dir, whatever `addon-zips-to-keep` is, without being asked to confirm. Only regular files directly inside it whose names are `<name>--<version>.zip`, as strongbox writes them, SHALL be deleted. A file that cannot be deleted SHALL be reported and SHALL NOT stop the others.

#### Scenario: Cleared

- **WHEN** the addons dir holds `everyaddon--1-2-3.zip`, `My Backup.zip` and `EveryAddon/old--1.zip`, and the user clears addon zips
- **THEN** only `everyaddon--1-2-3.zip` is deleted

### Requirement: Game tracks are checked before installing

A strict addons dir SHALL only accept an addon for its own game track. A relaxed one SHALL accept the nearest game track in its order of preference, and a WARN about the installed addon SHALL name both game tracks. When an addon is refused, the user SHALL be told which game tracks were looked for and which the addon has. This SHALL apply to addons from the catalogue, a URL and a zip file.

#### Scenario: Strict

- **WHEN** an addon with only a classic release is installed from search or a URL into a strict retail addons dir
- **THEN** nothing is installed, and the user is told no Retail release was found and that it has a Classic one

#### Scenario: Relaxed

- **WHEN** the same addon is installed into a relaxed retail addons dir
- **THEN** it is installed, and a WARN about it says it is for Classic and the addons dir is for Retail

### Requirement: Game tracks of a local zip file

The game tracks of a local zip file SHALL be those of the `.toc` files directly inside its top-level directories, read as for an installed addon. One suitable `.toc` file SHALL be enough. A strict addons dir SHALL refuse a zip with none, including a zip whose `.toc` files name no known game track. A relaxed addons dir SHALL install it and log a WARN about it.

#### Scenario: Strict and unsuitable

- **WHEN** a zip whose only `.toc` declares interface version 11507 is installed into a strict retail addons dir
- **THEN** it is refused, the zip is kept, and nothing in the addons dir changes

#### Scenario: Relaxed and unsuitable

- **WHEN** the same zip is installed into a relaxed retail addons dir
- **THEN** it is installed and a WARN is logged about it

#### Scenario: One of several directories suits

- **WHEN** a zip has one directory for classic and one for retail, and is installed into a strict retail addons dir
- **THEN** it is installed and no WARN is logged

#### Scenario: No known game track

- **WHEN** a zip whose only `.toc` declares interface version `00000` is installed into a strict addons dir
- **THEN** it is refused, and the user is told its game tracks are not known

#### Scenario: Oversized .toc

- **WHEN** a zip's only `.toc` is over 1 MiB
- **THEN** the file is not read, and the zip's game tracks are not known

#### Scenario: Downloaded from a host

- **WHEN** a release for retail is downloaded whose `.toc` files only declare classic, and the addons dir is strict retail
- **THEN** it is installed, as its release names its game tracks
