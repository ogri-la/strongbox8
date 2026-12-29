# Proposal

## Why

Strongbox 8 downloads more than it needs to, gives up after one failure, and has no way to clear what it has stored. This is section 2 of `docs/v7-feature-gaps.md`. Downloading and caching belong to boardwalk; strongbox asks for a URL and says what it accepts.

## What Changes

- **View > Refresh asks each addon's host again (6b).** Today it can reuse an answer up to an hour old, so a release published minutes ago is not offered. Each Refresh now costs one request per addon; today a second one within the hour costs none.
- **ETags (3k).** An expired response or an existing file is downloaded again only when the host says it changed.
- **Three attempts (2k)** on connection errors and server errors, for every download. Strongbox 7 did this for API requests only.
- **Requests over a host's limit.** When a host refuses a request because its request limit is reached, the stored answer is used, with a warning. Without `GITHUB_TOKEN`, GitHub allows 60 requests an hour and ETags do not save any of them.
- **Cache menu (1c).** Clear the HTTP cache, the downloaded addon zips, the catalogues, or all three.
- **Updates download together and install one at a time (4k),** ordered by name. Re-installs do the same.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `bw/http-cache`: how long responses are kept, asking whether they changed, using them when a host's limit is reached, attempts, and clearing.
- `strongbox/update-checking`: which stored answers a check may use.
- `strongbox/startup`: what Refresh asks for again.
- `strongbox/catalogue`: clearing catalogues, and asking whether one has changed.
- `strongbox/addon-updating`: downloads together, installs in order.
- `strongbox/addon-installation`: clearing downloaded zips.
- `strongbox/gui`: the Cache menu.

## Impact

- `bw/http_utils`: the caching transport, a new transport that repeats failed requests, `DownloadFile`, `PruneCache`.
- `bw/core`: wiring, and calls to expire and to clear the cache.
- `strongbox/src`: `startup.go`, `provider.go`, `catalogue.go`, `update.go`, `install.go`, `addons_dir.go`.
- No new dependencies.

## Non-goals

- A built-in catalogue (1k). Without a download, the copy from an earlier one is used, as today. Only an installation that has never been online has none.
- Clearing log files. Strongbox 8 has none until section 3.
- Deleting `WowMatrix.dat`, `.wowman.json` and `.strongbox.json` files (2c), left out by decision.
- An installation plan shown to the user. Installing in a fixed order makes one possible later.
- Showing these warnings in the GUI. That is section 3.
- The changelog. It is updated once all the sections are done.
