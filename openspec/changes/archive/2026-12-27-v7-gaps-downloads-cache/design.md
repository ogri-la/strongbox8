# Design

## Context

- Requests pass through `http.Client` → `FileCachingRequest` (cache, redirects, allow-list) → `Egress` (credentials, allow-list) → network. Each is an `http.RoundTripper` wrapping the next: the decorator pattern.
- A cache entry is a file: the response as `httputil.DumpResponse` writes it, headers included, so an `ETag` is already stored. Its age is its modification time.
- `SetDataDir` prunes entries at startup using the same hour that decides freshness, so what an `ETag` could save is deleted first.
- `DownloadFile` bypasses the cache (`NoCache`) and accepts only HTTP 200. Catalogues and zips use it.
- Checked on 2026-12-27: `raw.githubusercontent.com` answers 304 for both catalogues, and so does the host a GitHub `release.json` redirects to.
- GitHub counts a 304 against the limit unless the request is authenticated.
- Most tests replace the client's whole transport with `FixtureTransport`, so they skip the cache and would skip retries. Tests using `App.SetNetwork` keep both.

## Goals / Non-Goals

**Goals:**

- One place, in boardwalk, for caching and repeating requests. Strongbox code that downloads does not change.
- Stay usable at 60 requests an hour.

**Non-Goals:**

- `Last-Modified`, `Cache-Control` and `Vary`. The hosts strongbox uses that support asking about changes send an `ETag`.
- Resuming partial downloads, or repeating one that breaks after its response has started.
- Waiting for a request limit to reset.

## Decisions

### Freshness and keeping are separate

Fresh is one hour (`MaxAge`), as today. Kept is 30 days, used only by `PruneCache`. An expired entry is read, its `ETag` sent, and on 304 its modification time is set to now and it is returned. This happens before the `StatusCode > 299` return.

An entry through a redirect host no longer allowed is not read at all, as today, so its `ETag` is not sent either.

### Refresh expires, it does not delete

`FileCachingRequest` holds one time: entries written before it are expired. Refresh sets it to now. Each URL is then asked about once, and repeats within the refresh are answered from the cache.

Alternative: delete the cache, as strongbox 7 does. That loses every `ETag`, and leaves nothing to fall back on when the request limit is reached.

### An `ETag` goes only to the host that sent it

A `release.json` is always behind a redirect to another host, and the `ETag` is that host's. An entry already records the origin of each redirect, so the last one, or the URL's own when there was none, is the origin the `ETag` belongs to. `follow` adds `If-None-Match` to the request for that origin only.

Alternative: carry the header across every redirect. That changes a rule in `bw/network-egress` made for security, for no gain.

### Files record what was downloaded

`DownloadFile` writes a small JSON record in the cache directory, keyed by URL: the `ETag`, the origin that sent it, and the SHA-256 of the file. `If-None-Match` is sent only when the destination exists and has that hash. A deleted corrupt catalogue, or a zip the user replaced, is therefore always downloaded in full. On 304 the file's modification time is set to now, because the catalogue's age and the pruning of zips are read from it.

`DownloadFile` takes the cache directory from its client's transport. A client that does not cache keeps no record.

Alternative: keep the catalogue in the response cache. That stores it twice.

### Repeating requests is its own transport

`Retry` wraps `Egress`, inside `FileCachingRequest`, so each redirect hop is repeated on its own and cached answers never reach it. It repeats on 500, 502, 503 and 504, and on errors it recognises as a connection failing, breaking or timing out. Everything else is returned at once, so `ErrEgressRefused`, `ErrTooLarge`, certificate errors and a fixture that does not exist are never repeated.

A name lookup failure (`net.DNSError`), an unreachable network and an unreachable host are not repeated. They are what being offline looks like, and repeating it would hold a refresh of 100 addons for about 40 seconds.

The wait between attempts is a function on `Retry`, and stops when the request is cancelled. `App.SetNetwork`, which is for tests, replaces it with one that returns at once.

### A stored response answers when the limit is reached

Without `GITHUB_TOKEN`, a user with more than 60 GitHub addons cannot refresh them all in an hour, and Refresh now asks every time. The stored release list is at worst old. The alternative is an addon that shows no update at all. The transport logs the WARN, as only it knows the entry's age.

This is limited to request limits. Answering a 404 or a server error this way would hide that an addon has been deleted or a host is down.

### Updating is two passes over one sorted list

The data is a sequence, sorted once by name then group ID.

1. Mark each addon busy and download its release, up to four at a time with `map_concurrently`. The release is kept with the addon.
2. For each in order: read the addon from state again, skip it if it can no longer be updated, install the zip, reload the addons dir.

Every download finishes before the first install, so the full list of what will be installed is known by then.

`zips_to_prune` matches zips by name, so installing one EveryAddon can delete the zip waiting for another EveryAddon, and two at the same version share a file name. An addon whose name already appears earlier in the list is downloaded in the second pass, just before it is installed.

`ReloadAddonsDir` rebuilds each row and loses its busy mark. It now keeps the mark, and `install_releases` clears each addon's when its turn ends.

`install_release` splits into a download step and an install step. Installing a specific release uses both, one after the other.

### Clearing

- Boardwalk deletes the entries in its cache directory, records for files included. It does not delete the directory, so its mode is kept.
- Zips are matched by the characters `slugify` can produce on both sides of `--`, not strongbox 7's `.+--.+\.zip`, which matches a user's own files, under the addons dir's lock.
- Catalogues are the files named `*-catalogue.json` in the catalogue directory. The user catalogue is in the config directory.
- Nothing is confirmed, as in strongbox 7: strongbox avoids asking the user.

## Risks / Trade-offs

- **Refresh uses up the limit without a token.** Each Refresh is one request per GitHub addon, so a user with 50 addons gets one an hour. Afterwards updates still show, but installing a GitHub addon not looked up before fails until the limit resets. The existing message says to set `GITHUB_TOKEN`.
- **A host that never answers** takes up to 93 seconds to fail, three 30 second timeouts and the waits, instead of 30.
- **The cache grows.** Entries last 30 days instead of an hour. GitHub release lists are the largest: 0.2 to 0.7 MB for three popular addons, so 100 such addons is about 50 MB. "Clear HTTP cache" removes them.
- **Clearing zips during an update** can delete one waiting to be installed. That install fails and is reported, and the addon is unchanged, as its zip is read before anything is removed.
