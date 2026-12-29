# Spec Delta

## ADDED Requirements

### Requirement: An addon's data names the web page of each source

The data of an installed addon SHALL include the web address of the addon at each source it is available from, its current source first. A source strongbox does not support SHALL be left out.

#### Scenario: Two sources

- **WHEN** an addon from github `a/b` is also available from wowinterface as `123`
- **THEN** its data lists `https://github.com/a/b` and `https://www.wowinterface.com/downloads/info123`
