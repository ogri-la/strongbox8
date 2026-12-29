# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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

### Requirement: Suspicious bundles are reported

When a zip's top-level directories fall into two or more prefix groups by their first three characters, the smallest group has three or fewer directories, and the groups are not all the same size, a WARN about the installed addon SHALL name every directory outside the largest group. Several groups of more than three directories each, such as Altoholic's `Altoholic*` and `DataStore*`, SHALL NOT be reported.

#### Scenario: Auctioneer

- **WHEN** a zip contains Auc-Advanced, Auc-Stat-Histogram, BeanCounter, Enchantrix and SlideBar
- **THEN** a WARN about the installed addon says BeanCounter, Enchantrix and SlideBar were also installed
