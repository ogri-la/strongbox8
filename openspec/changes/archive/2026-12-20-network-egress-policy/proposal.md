## Why

Strongbox fetches whatever URL it is given. Download URLs come from host API responses, and nothing checks where they point (F5 in `docs/security-review.md`).

- GitLab release links are written by the project owner. The GitLab `release.json` link is not even checked for `external`, so any GitLab project owner can make strongbox send a GET to any URL, including the local network.
- The HTTP cache follows redirects itself and copies every header, including `Authorization`, to any host and over plain HTTP (F3). The token stays on GitHub today only because GitHub's API does not redirect elsewhere.
- `GITHUB_TOKEN` is read from the environment on every request (F11).

Strongbox talks to a small, known set of hosts that all support HTTPS, so it can refuse everything else (D3, D5, D9, D11).

## What Changes

- **BREAKING:** HTTP requests are made only over HTTPS, and only to hosts on an allow-list. Anything else is refused before any connection is made.
- Each addon source declares the hosts it uses, including the hosts its downloads redirect to. The allow-list is those hosts, plus the hosts of the default catalogue locations, plus GitHub's API.
- **BREAKING:** a catalogue location in the user's settings on a host that is not allowed is refused with a WARN. Previously any HTTPS host was accepted.
- A download URL is checked against the hosts of the source that produced it when the update is built.
- GitLab `release.json` links are held to the same rules as zip links: not external, and on an allowed host.
- Redirects:
  - every hop is checked against the allow-list;
  - a redirect to plain HTTP is refused;
  - at most 10 hops are followed;
  - only `Accept` and `User-Agent` are carried to the next hop.
- Credentials are attached by the HTTP transport, per host, at each hop. The GitHub token is read from the environment once at startup and sent only to `api.github.com` over HTTPS. It is never put into application state or logs.
- The HTTP cache directory is created with mode `0o700` and cache files with `0o600`.

## Capabilities

### New Capabilities

- `bw/network-egress`: HTTPS only, the host allow-list, redirect handling and per-host credentials in boardwalk's HTTP layer.
- `strongbox/network-access`: the hosts each strongbox source uses, checks on download URLs and `release.json` links, and catalogue location hosts.

### Modified Capabilities

- `bw/http-cache`: the cache directory and files are private to the user.
- `strongbox/update-checking`: the GitHub token is read once at startup and sent only to GitHub's API.

## Impact

- `bw/http_utils/http_utils.go`:
  - a new egress transport (allow-list, HTTPS only, credentials);
  - the rewritten redirect hop in `FileCachingRequest.RoundTrip`;
  - cache file and directory modes.
- `bw/core/core.go`: the app's HTTP client is built with the egress transport, and providers register their hosts.
- `strongbox/src/source.go`, `github_api.go`, `gitlab_api.go`, `wowinterface_api.go`, `selfupdate.go`, `catalogue.go`, `settings.go`: declared hosts, download URL checks, `release.json` link rules, removal of `github_headers`' token handling, and catalogue location hosts.
- `strongbox/main.go`: reads `GITHUB_TOKEN` once.
- Tests:
  - unit tests for the transport;
  - fixtures of real redirect chains recorded once per source;
  - one install per source against the real hosts during apply.
- No new dependencies.
