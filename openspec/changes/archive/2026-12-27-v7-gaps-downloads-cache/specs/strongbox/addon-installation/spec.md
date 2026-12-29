# Spec Delta

## ADDED Requirements

### Requirement: Clearing downloaded zips

The user SHALL be able to delete every downloaded zip in the selected addons dir, whatever `addon-zips-to-keep` is, without being asked to confirm. Only regular files directly inside it whose names are `<name>--<version>.zip`, as strongbox writes them, SHALL be deleted. A file that cannot be deleted SHALL be reported and SHALL NOT stop the others.

#### Scenario: Cleared

- **WHEN** the addons dir holds `everyaddon--1-2-3.zip`, `My Backup.zip` and `EveryAddon/old--1.zip`, and the user clears addon zips
- **THEN** only `everyaddon--1-2-3.zip` is deleted
