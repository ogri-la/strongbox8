# strongbox/download-limits Specification

## Purpose
Sets how large each kind of download strongbox makes may be, so a host or a hostile file cannot exhaust memory or disk.

## Requirements

### Requirement: Download size caps

Strongbox SHALL cap each download at:

| download | cap |
|---|---|
| addon zip | 50 MiB |
| catalogue | 32 MiB |
| host API response | 16 MiB |
| `release.json` | 1 MiB |
| `.toc` file fetched from a host | 1 MiB |

A download over its cap SHALL fail with an error naming the URL and the cap. For an addon, the user SHALL be told the addon's download is larger than strongbox allows. A failed catalogue download SHALL keep any local copy, as for other catalogue download failures.

#### Scenario: Large addon

- **WHEN** an addon's update zip is 60 MiB
- **THEN** it is not installed, no zip is left in the addons dir, and the user is told it is larger than the 50 MiB strongbox allows

#### Scenario: Addon under the cap

- **WHEN** an addon's update zip is 37 MiB
- **THEN** it is installed

#### Scenario: Oversized API response

- **WHEN** a host API response is 20 MiB
- **THEN** checking that addon for updates fails with a WARN and other addons are checked
