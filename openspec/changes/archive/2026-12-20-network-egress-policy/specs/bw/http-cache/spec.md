## MODIFIED Requirements

### Requirement: Cache location

The HTTP cache SHALL be stored in a `cache` directory inside the application's data directory, not in a shared system directory. The cache directory SHALL be readable only by the user (mode `0o700`), and cache files SHALL be readable and writeable only by the user (mode `0o600`).

#### Scenario: Location

- **WHEN** the application's data directory is `/tmp/data/app`
- **THEN** cache entries are written under `/tmp/data/app/cache`

#### Scenario: Private cache

- **WHEN** a response is cached
- **THEN** the cache directory's mode is `0o700` and the cache file's mode is `0o600`

#### Scenario: Existing cache directory

- **WHEN** the cache directory exists with mode `0o755`
- **THEN** its mode is changed to `0o700` when the application starts
