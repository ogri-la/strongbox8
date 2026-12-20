# strongbox/network-access Specification

## Purpose
Names the hosts strongbox talks to, and keeps downloads, `release.json` files and catalogues on those hosts.

## Requirements

### Requirement: Strongbox's allowed hosts

Strongbox SHALL register as allowed:

- the hosts each addon source uses for its API, its downloads and the hosts those downloads redirect to;
- the hosts of the default catalogue locations;
- GitHub's API, for checking for a newer strongbox.

The allowed hosts SHALL be fixed in the application. They SHALL NOT be derived from catalogues or host responses.

#### Scenario: GitHub release download

- **WHEN** a GitHub addon's update is downloaded from `github.com` and redirected to GitHub's asset storage host
- **THEN** the download succeeds

#### Scenario: Host from a catalogue entry

- **WHEN** a catalogue entry's `url` names `example.org`
- **THEN** `example.org` is not allowed

### Requirement: Download URLs belong to their source

An update's download URL SHALL use HTTPS and SHALL name one of the hosts of the source that produced the update. An update whose download URL does not SHALL be excluded, with a WARN naming the addon and the URL's host. A `release.json` or `.toc` URL from a host's response SHALL follow the same rule, and one on another host SHALL NOT be downloaded.

#### Scenario: GitHub release.json and .toc file on another host

- **WHEN** a GitHub release's `release.json` asset, or a repository's `.toc` file, has a download URL that names `example.org`
- **THEN** neither file is downloaded

#### Scenario: GitLab link on another host

- **WHEN** a GitLab release has a link of type `package`, not marked external, whose URL names `example.org`
- **THEN** that link does not become an update
- **AND** a WARN names the addon and `example.org`

#### Scenario: GitLab direct asset URL on the right host

- **WHEN** a GitLab link's `direct_asset_url` is on gitlab.com and its `url` names `example.org`
- **THEN** that link does not become an update
- **AND** a WARN names the addon and `example.org`

### Requirement: GitLab release.json links follow the rules for zip links

A GitLab release's `release.json` link SHALL be used only when it is not marked external and its URL uses HTTPS on a GitLab host. Otherwise the release SHALL be classified as though it had no `release.json`.

#### Scenario: External release.json

- **WHEN** the newest GitLab release has a `release.json` link marked external
- **THEN** no `release.json` is downloaded

### Requirement: Catalogue locations are on allowed hosts

A catalogue location in the user's settings whose source URL names a host that is not allowed SHALL be discarded when settings are read, with a WARN naming the location and its host.

#### Scenario: Catalogue on another host

- **WHEN** the settings list a catalogue location with source `https://example.org/catalogue.json`
- **THEN** that location is discarded with a WARN
- **AND** the other catalogue locations are kept
