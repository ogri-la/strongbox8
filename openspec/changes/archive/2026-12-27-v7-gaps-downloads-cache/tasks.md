# Tasks

Write each test first and see it fail. Requests in tests are answered by `FixtureTransport` through `App.SetNetwork`, so the cache and retries are included.

## 1. HTTP cache (boardwalk)

- [x] 1.1 Revalidate expired entries: send `If-None-Match`, on 304 make the entry fresh and return it. Verify: tests for unchanged, changed, no `ETag`, and a 302 to another host where only the second host is sent the `ETag`; no caller sees a 304.
- [x] 1.2 Keep entries for 30 days and prune by that. Verify: at startup an entry 2 days old is kept and one 31 days old is deleted.
- [x] 1.3 Add expiring every entry. Verify: an entry stored 10 minutes ago is asked about once, then answered from the cache.
- [x] 1.4 Return the stored entry when the request limit is reached, with a WARN giving its age. Verify: tests for 429, 403 with each header, a plain 403, 404, and nothing stored.
- [x] 1.5 Revalidate file downloads with a record of `ETag` and hash. Verify: tests for 304 (same contents, new modification time), a missing file, an altered file, and a changed response.
- [x] 1.6 Add clearing the cache. Verify: entries and records are gone, the directory's mode is unchanged, and a file beside the directory is untouched.

## 2. Repeating failed requests (boardwalk)

- [x] 2.1 Add the `Retry` transport between the cache and `Egress`. Verify: tests for 503 then 200, 500 three times, 404, a refused host, a name that cannot be looked up, a connection reset, and the waits of one then two seconds using a recorded wait.
- [x] 2.2 `App.SetNetwork` turns the wait off. Verify: the `bw` and `strongbox` tests take no longer than before.

## 3. Refresh

- [x] 3.1 The Refresh menu item expires stored responses first; startup and changing addons dir do not. Verify: a release published after a check 10 minutes ago is offered after Refresh, and not requested after a restart.
- [x] 3.2 With the request limit reached, an addon checked before keeps its updates. Verify: test with a 403 fixture and an expired entry.

## 4. Updating several addons

- [x] 4.1 `ReloadAddonsDir` keeps busy marks. Verify: a busy row stays busy across a reload, and an installed addon's does not stay busy afterwards.
- [x] 4.2 Split installing a release into download and install, and make `UpdateAddons` and `ReinstallAddons` download together then install in order. Verify: tests with a fixture that holds one download back, for order, one failed download, an addon uninstalled by an earlier install (its zip deleted), and two addons with the same name with `addon-zips-to-keep` 0. Run with `-race`.
- [x] 4.3 Both jobs expect every addon, including those skipped or failed. Verify: test of each job's total, and that no job is left running.

## 5. Clearing from the menu

- [x] 5.1 Add clearing zips and catalogues. Verify: tests for the files kept and deleted in both specs' scenarios, and a property test that every name `downloaded_addon_fname` gives is matched.
- [x] 5.2 Add the Cache menu and its four services. Verify: workflow test for each item, and for no addons dir.

## 6. Finish

- [x] 6.1 Mark 6b, 1c, 2k, 3k and 4k in `docs/v7-feature-gaps.md` as done, with log files noted as section 3, and add this section's decisions to its Decisions, as the changelog is written from them. Verify: read the diff.
- [x] 6.2 Run `./manage.sh test`, `./manage.sh lint` and `openspec validate v7-gaps-downloads-cache --strict`. Verify: all exit 0.
- [x] 6.3 Run the built app with a throwaway profile under Xvfb: Refresh, update all, and each Cache item. Verify: screenshots and the log.
