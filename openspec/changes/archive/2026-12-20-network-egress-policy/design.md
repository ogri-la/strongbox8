## Context

See proposal.md for the motivation, and `docs/security-review.md` (F3, F5, F11, D3, D5, D9, D11).

- The app's client is `http.Client{Transport: &FileCachingRequest{}}` (`bw/core/core.go:213`). `SetDataDir` finds the cache by asserting the client's transport is a `FileCachingRequest`.
- `FileCachingRequest.RoundTrip` follows 301/302 itself, so a redirected response (such as a `release.json`) is cached under the original URL's key. It copies all headers to the redirect and then uses an inner `http.Client`, which follows further redirects with Go's own rules.
- Callers pass headers per request. `github_headers()` reads `GITHUB_TOKEN` on every call and adds `Authorization`.
- bw tests use `httptest` servers on `http://127.0.0.1`: 5 in `bw/http_utils` and `bw/core`.
- The settings already discard a catalogue location whose source is not an `https://` URL (`settings.go:632`).

## Goals / Non-Goals

**Goals:**

- One enforcement point that every request, redirect hop and file download passes through.
- Credentials attached by the transport, never by callers, so they cannot follow a redirect.
- Allowed hosts known in advance and fixed in code, checked against real redirect chains.

**Non-Goals:**

- Converting `http://` to `https://` for known hosts in input. That is part of parsing input URLs, in `strict-input-schemas`; here plain HTTP is simply refused.
- Checking host certificates beyond Go's defaults.
- Per-source allow-lists inside the transport. The transport enforces the union, and per-source rules are checked where updates are built (see below).

## Decisions

### An egress transport under the cache

The chain is `FileCachingRequest` → `Egress` → `DefaultTransport()`. `Egress` is a `RoundTripper` holding the allow-list and the credentials:

- It refuses a request whose scheme is not `https` or whose host is not allowed.
- It removes any `Authorization` header the caller set.
- It adds the registered credential for the request's host, if any.

`FileCachingRequest` gains an `Allow func(*url.URL) error`, set from the same allow-list. It checks the requested URL before reading the cache, so a cached response for a host no longer allowed is not served.

- Alternative considered: putting the egress transport outermost. Rejected: the redirect hops made inside the cache would bypass it.
- Alternative considered: removing the manual redirect hop and letting `http.Client` follow redirects. Rejected: redirected responses would be cached under signed, short-lived URLs instead of the original key, so `release.json` files would stop being cached (the reason the hop exists).

### Redirects inside the cache: a loop, not an inner client

The manual hop becomes a loop of at most 10 hops through `Next` (the egress transport). It handles 301, 302, 303, 307 and 308 as GET, carries only `Accept` and `User-Agent`, and checks each target against the allow-list and the HTTPS rule. The inner `http.Client` is removed.

The app's `http.Client` gets a `CheckRedirect` that returns `http.ErrUseLastResponse`. Every redirect is then handled in the one place, and a transport used without the cache cannot follow one silently.

### Credentials registered once, by host

`EgressPolicy.SetCredential(host, header, value)` (`App.SetCredential`) may be called once per host; a second call panics as a programming error. `strongbox/main.go` calls `RegisterGithubToken(app, os.Getenv)` once, which registers the token for `api.github.com`. `github_headers()` keeps only `Accept`.

`App.SetNetwork(rt)` replaces only the transport that makes real requests, below the cache, the redirect loop and the egress transport. Tests use it to run the whole chain against fixtures.

The value is held in an unexported field, so the `Egress` value prints without the token, and it is never put in state. A test logs requests at DEBUG level and checks that no log line contains the token.

### Allowed hosts are registered by providers

`core.App` gains `AllowHosts(host ...string)`. Strongbox's provider registers its hosts when it starts.

Each `AddonSource` gets a `Hosts() []string` method. The hosts come from real redirect chains recorded with `curl --location`, without a token, on 2026-12-20, kept in `strongbox/src/testdata/redirect-chains.json`:

- **GitHub:** `api.github.com`, `github.com`, `raw.githubusercontent.com` (the contents `download_url`) and `release-assets.githubusercontent.com` (where release assets redirect to).
- **GitLab:** `gitlab.com` and `cdn.artifacts.gitlab-static.net` (where job artifact links redirect to). Generic package links are served by `gitlab.com` itself.
- **WoWInterface:** `api.mmoui.com` and `cdn.wowinterface.com`. Its downloads do not redirect.

The catalogue hosts (`raw.githubusercontent.com`) and the self-update check (`api.github.com`) are added as well.

`objects.githubusercontent.com` is not on the list. GitHub's `/meta` names it only for Actions, and no recorded chain uses it. A test checks that every hop in the fixture file is on its source's host list, so the fixture is enforced and not only documentation.

### Download URLs are checked where updates are built

A pure function `download_url_allowed(source, raw_url)` checks HTTPS and the source's hosts. It is applied to the assets strongbox would use, in a host's API response, before they are classified (`allowed_github_assets`, `allowed_gitlab_links`). Assets strongbox never uses, such as a GitLab `runbook` link or an external link, are neither checked nor warned about. Filtering before classification means an asset that will not be downloaded cannot change how the others are classified, or count as a release with files to install. An asset that fails is excluded with a WARN naming the addon and the host. A GitLab link is checked on both its `url` and its `direct_asset_url`, which redirects to it. For GitLab, the same function plus "not external" gates the `release.json` link. `keep_allowed_downloads` still checks the finished updates.

This also stops a GitHub update from pointing at a GitLab host and the reverse, which the transport's union could not do.

### Catalogue locations from settings

`validate_settings` discards a catalogue location whose host is not allowed. Only the default hosts are allowed, so a user-added catalogue on another host is refused with a WARN, which `docs/security-review.md` (D5) asks for: any relaxation must be explicit.

### Tests with fixtures, not local servers

`Egress` has a `Next` transport. Its tests use `FixtureTransport` with `https://` URLs, so production code needs no exception for loopback addresses or plain HTTP. `FixtureTransport` records each request's headers as well as its URL, so tests can check which hop carried a credential.

The allow-list and credentials belong to an `EgressPolicy` held by `App`, not found by inspecting the transport. Tests that replace the app's transport with a fixture transport still register hosts and credentials without error. Those tests keep bypassing the egress and cache layers, because adding caching to them would change what they check. Only the tests that need the real chain build it over a fixture transport: the token scenario and one redirected download per source from the recorded chains.

An explicit port other than 443 is refused, because hosts are matched by name only.

## Risks / Trade-offs

- [A host's download path changes, for example GitHub moves asset storage, and installs fail] → The refusal error names the host, the fixtures record the chains, and the review file asks for one live install per source before archive.
- [User-added catalogue locations on other hosts stop working] → Reported at WARN with the host. Recorded as an intended consequence of D5.
- [Refusing redirects in `CheckRedirect` breaks a caller that relied on the client following them] → Every request goes through `FileCachingRequest`, which follows them itself. Covered by the existing download tests.

## Migration Plan

- The cache directory's mode is set to `0o700` at startup. Existing cache files are rewritten as they expire; existing entries are not re-moded one by one.
