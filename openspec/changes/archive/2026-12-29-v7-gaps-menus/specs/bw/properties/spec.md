# Spec Delta

## ADDED Requirements

### Requirement: A provider can open Properties

A provider SHALL be able to open Properties for a result, in the current tab, whether or not a tab lists it.

#### Scenario: Not in a tab

- **WHEN** a provider opens Properties for a result that no tab shows
- **THEN** the current tab's side panel shows that result
