# Spec Delta

## MODIFIED Requirements

### Requirement: Changing game track and strictness

The user SHALL be able to set an addons dir's game track to any supported game track, and its strictness on or off. The form for each SHALL start at the addons dir's current value. Either change SHALL be saved and SHALL cause the addons dir's addons to be re-evaluated: the `.toc` file and update chosen for each addon SHALL follow the new game track and strictness.

#### Scenario: Strict to relaxed

- **WHEN** a strict retail addons dir holds an addon whose only update is for classic, and the user turns strictness off
- **THEN** the addon is offered the classic update

#### Scenario: Change game track

- **WHEN** the user changes an addons dir from retail to classic
- **THEN** addons with a classic `.toc` file show that `.toc` file's details

#### Scenario: Form starts at the current value

- **WHEN** the user chooses "Set strictness" on a relaxed classic addons dir
- **THEN** "Strict" is not ticked
