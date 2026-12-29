# Spec Delta

## ADDED Requirements

### Requirement: Searching by an installed addon's tag

Clicking the tags of an installed addon SHALL list them. Choosing one SHALL show the search tab with that tag as its only filter and no search text.

#### Scenario: Tag chosen

- **WHEN** an installed addon has the tags `bags` and `bank` and the user chooses `bags`
- **THEN** the search tab lists the addons with the tag `bags`
