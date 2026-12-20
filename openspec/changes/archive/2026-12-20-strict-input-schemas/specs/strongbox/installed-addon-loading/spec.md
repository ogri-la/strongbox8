## MODIFIED Requirements

### Requirement: Addons are ignored implicitly

An addon SHALL be implicitly ignored when:

- any of its directories contains a `.git`, `.hg` or `.svn` directory; or
- any of its `.toc` files has a `Version` containing `@project-version@`; or
- the nfo object describing any of its directories is a legacy-host nfo object, naming a host that no longer exists; or
- any of its directories has an nfo file that is invalid.

The first three conditions SHALL NOT apply when its nfo data explicitly sets ignore to false; an invalid nfo file cannot set it. An ignored member SHALL make its whole group ignored. The reason an addon is ignored SHALL be logged at INFO when the addons dir is loaded and SHALL be included in the addon's inspection report.

#### Scenario: Git checkout without nfo

- **WHEN** `EveryAddon/` contains `.git/` and has no nfo file
- **THEN** EveryAddon is ignored

#### Scenario: Unrendered version template

- **WHEN** a `.toc` has `## Version: @project-version@`
- **THEN** the addon is ignored

#### Scenario: Explicit un-ignore wins

- **WHEN** `EveryAddon/` contains `.git/` and its nfo data sets ignore to false
- **THEN** EveryAddon is not ignored

#### Scenario: Ignored member ignores the group

- **WHEN** one of two directories in a group is ignored
- **THEN** the group's addon is ignored

#### Scenario: Host that no longer exists

- **WHEN** an addon's nfo object names `tukui-classic-tbc`
- **THEN** the addon is ignored, the reason naming the host

#### Scenario: Legacy addon explicitly un-ignored

- **WHEN** an addon's nfo data is a grouping-only object with `ignore?` false, written when the user stopped ignoring a CurseForge addon
- **THEN** the addon is not ignored

#### Scenario: Invalid nfo file

- **WHEN** an addon's nfo file is not valid JSON
- **THEN** the addon is ignored, the reason naming the file
