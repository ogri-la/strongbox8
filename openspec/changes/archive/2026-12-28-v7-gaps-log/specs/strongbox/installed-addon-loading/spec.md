# Spec Delta

## ADDED Requirements

### Requirement: Messages from loading say what they are about

Loading addons into the installed tab SHALL log these at WARN, naming the result they are about:

| problem | about |
|---|---|
| an nfo file that is invalid or cannot be read | the directory |
| a `.toc` file that cannot be read | the directory |
| a directory with no usable `.toc` file | the addons dir |
| a directory whose name is not valid | the addons dir |

#### Scenario: Invalid nfo file

- **WHEN** an addon's directory has an invalid nfo file
- **THEN** the addon's row shows `1 warning`, and none after "Fix metadata"

#### Scenario: Fixed outside strongbox

- **WHEN** the user deletes that nfo file themselves and refreshes
- **THEN** the addon's row shows no warnings

#### Scenario: No title

- **WHEN** an addon's `.toc` file has no title
- **THEN** no WARN is logged about it

#### Scenario: Not an addon

- **WHEN** the addons dir has a directory without a `.toc` file
- **THEN** a WARN about the addons dir names it

### Requirement: Counts restart before addons are loaded again

When the user refreshes, every count SHALL be restarted before addons are loaded again. When the user changes an addon, the counts for that addon SHALL be. Starting strongbox SHALL NOT restart counts after its addons are loaded.

#### Scenario: Starting

- **WHEN** strongbox starts with an addon whose nfo file is invalid, and the refresh at startup finishes
- **THEN** the addon's row shows `1 warning`
