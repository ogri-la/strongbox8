# Spec Delta

## ADDED Requirements

### Requirement: Debug option

Strongbox SHALL accept a `--debug` option. It SHALL set the verbosity to `debug` and write a shareable log file to the `logs` directory in its data directory, logging where the file is.

#### Scenario: Debug

- **WHEN** strongbox is started with `--debug`
- **THEN** DEBUG messages are logged, and a new file in `logs` begins with strongbox's version
