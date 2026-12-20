## 1. Real redirect chains

- [x] 1.1 Record, without a token, the redirect chain of one real download per source: a GitHub release asset, a GitLab release link with a direct asset URL, and a WoWInterface `getfile.php` download. Record the GitHub contents `download_url` host and the default catalogue URLs too. Keep them as fixtures in `strongbox/src/testdata`
- [x] 1.2 Derive each source's host list from the fixtures and note it in `design.md`

## 2. bw: egress transport

- [x] 2.1 Write failing tests for `Egress`: allowed host, host not allowed, plain HTTP, case-insensitive host match, a caller-set `Authorization` removed, a credential added only on its host
- [x] 2.2 Implement `Egress` in `bw/http_utils`, with the allow-list and once-only credential registration
- [x] 2.3 Write failing tests for the redirect loop in `FileCachingRequest`: disallowed target, plain HTTP target, 11 hops, caller headers not carried, credential not carried to another host and re-added on its own host, a redirected response cached under the original key
- [x] 2.4 Replace the manual hop and its inner client with the loop, and add the `Allow` check before reading the cache, with a test for a cached entry whose host is no longer allowed
- [x] 2.5 Build the app's client as `FileCachingRequest` → `Egress` → `DefaultTransport()` with a `CheckRedirect` returning `http.ErrUseLastResponse`, and add `App.AllowHosts`. Keep `SetDataDir`'s cache lookup working
- [x] 2.6 Create the cache directory with `0o700` (changing an existing one at startup) and cache files with `0o600`, with tests
- [x] 2.7 Write a test that logs requests at DEBUG level with a credential registered and checks that no log line contains it

## 3. strongbox: hosts and URLs

- [x] 3.1 Add `Hosts()` to `AddonSource` for GitHub, GitLab and WoWInterface from task 1.2, and register them with the catalogue and self-update hosts when the provider starts
- [x] 3.2 Write failing tests for `download_url_allowed`, then implement it and apply it where GitHub, GitLab and WoWInterface responses become updates, excluding failures with a WARN. Apply it also to the GitHub `release.json` downloads and the `download_url` of `.toc` files in repository contents
- [x] 3.3 Write a failing test for an external GitLab `release.json` link and one on another host, then apply the same rules to the `release.json` link
- [x] 3.4 Read `GITHUB_TOKEN` once in `strongbox/main.go` and register it for `api.github.com`. Remove the token from `github_headers()`. Update the rate-limit message if it mentions reading the variable
- [x] 3.5 Write failing tests that `validate_settings` discards a catalogue location on a host that is not allowed, with a WARN, and keeps the others, then implement it
- [x] 3.6 Update the GitHub, GitLab and WoWInterface fixture tests so their download URLs and redirect targets use the recorded hosts

## 4. Finish

- [x] 4.1 Run `./manage.sh test` with `DISPLAY` unset and the `revive` linter, and fix any failures
- [x] 4.2 Run the application with a fresh data directory and install one addon from each source through the real hosts, then check for updates. Confirm no request is refused and the cache files are `0o600`. Captured as `strongbox/src/live_network_test.go`, run with `go test -tags livenetwork -run Test_live ./src/`
- [x] 4.3 Add a CHANGELOG entry (noting that catalogue locations on other hosts are refused) and commit
