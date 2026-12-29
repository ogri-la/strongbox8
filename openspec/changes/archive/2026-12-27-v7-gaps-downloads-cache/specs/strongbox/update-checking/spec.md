# Spec Delta

## MODIFIED Requirements

### Requirement: Checks see new releases

An update check SHALL NOT be answered from an HTTP response stored more than one hour earlier, unless the host confirms it has not changed or refuses the request because its request limit is reached.

#### Scenario: Release published after the first check

- **WHEN** an addon was checked two hours ago, a new release has been published since, and the user checks again
- **THEN** the new release is offered as the update

#### Scenario: Request limit reached

- **WHEN** an addon was checked two hours ago, GitHub's request limit is reached, and the user checks again
- **THEN** the updates found two hours ago are still offered and a WARN is logged

### Requirement: GitHub token

When the `GITHUB_TOKEN` environment variable is set when strongbox starts, requests to GitHub's API (`api.github.com`) SHALL be authenticated with it. The variable SHALL be read once, at startup. The token SHALL be sent only to `api.github.com` over HTTPS, SHALL NOT be sent to any other host, including GitHub hosts that downloads redirect to, and SHALL NOT be stored in application state, written to disk or logged. A GitHub rate-limit response that no stored response answers SHALL be reported to the user as the request quota being exceeded.

#### Scenario: Rate limited

- **WHEN** the GitHub API responds with HTTP 403 and no requests remaining, and no stored response exists
- **THEN** the user is told GitHub's request quota has been exceeded

#### Scenario: Token sent to the API only

- **WHEN** `GITHUB_TOKEN` is set and an addon's release list and its `release.json` are fetched
- **THEN** the release list request carries the token
- **AND** the `release.json` request does not

#### Scenario: Read once

- **WHEN** `GITHUB_TOKEN` is changed in the environment after strongbox has started
- **THEN** requests carry the token read at startup
