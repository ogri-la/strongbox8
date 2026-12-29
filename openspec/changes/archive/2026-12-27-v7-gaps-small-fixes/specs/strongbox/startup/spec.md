# Spec Delta

## MODIFIED Requirements

### Requirement: Logging verbosity

Strongbox SHALL log to standard error at INFO level by default, and SHALL accept a verbosity option of `debug`, `info`, `warn` or `error`. An unknown verbosity SHALL be refused with a non-zero exit status. The log SHALL have no colour codes when the environment variable `NO_COLOR` is set to anything but an empty string.

#### Scenario: Debug opt-in

- **WHEN** strongbox is started with verbosity `debug`
- **THEN** DEBUG messages are logged

#### Scenario: NO_COLOR set

- **WHEN** `NO_COLOR` is `1` and a WARN is logged
- **THEN** the output has no escape sequences

## ADDED Requirements

### Requirement: Version option

Strongbox SHALL accept a `--version` option that prints its name and version to standard output and exits with status 0, without starting the GUI, reading settings or writing files.

#### Scenario: Version

- **WHEN** strongbox 8.0.0 is started with `--version` and no display is available
- **THEN** it prints `strongbox 8.0.0` and exits with status 0
