## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Extraction stays inside the addons dir with fixed modes

Extraction SHALL write only inside the addons dir and SHALL NOT follow a symbolic link, whether in the zip or already present in the addons dir, and whether it points inside or outside the addons dir. An entry whose path would pass through a symbolic link SHALL stop the extraction with an error. An install SHALL be refused before anything is removed or written when a path the zip writes passes through a symbolic link in the addons dir, needs a directory where something else exists, or writes a file over something that is not a regular file. Paths beneath a top-level directory the install removes first, such as the previous version's, SHALL NOT be checked. An existing file SHALL be replaced, never written through. A downloaded zip whose install is refused SHALL be deleted. Extracted files SHALL be created with mode `0o644` and directories with `0o755`, whatever the zip records.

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

#### Scenario: Symlink to another addon

- **WHEN** `EveryAddon/Media` in the addons dir is a symbolic link to `OtherAddon`, and a zip containing `EveryAddon/Media/a.tga` is extracted
- **THEN** nothing is written to `OtherAddon` and the extraction fails with an error

#### Scenario: Executable bit in the zip

- **WHEN** a zip records `EveryAddon/run.sh` with mode `0o777`
- **THEN** the extracted `EveryAddon/run.sh` has mode `0o644`

#### Scenario: Existing file and directory modes

- **WHEN** `EveryAddon` exists with mode `0o700` and `EveryAddon/EveryAddon.toc` with mode `0o600`, and a zip containing both is extracted
- **THEN** `EveryAddon` has mode `0o755` and `EveryAddon/EveryAddon.toc` has mode `0o644`
