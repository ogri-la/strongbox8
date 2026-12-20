## 1. Measurements

- [x] 1.1 Download the zips of the 15 most-downloaded GitHub addons under 50 MiB from the catalogue builder's data, without installing them, into a new empty scratch directory. Record each one's declared unpacked total, entry count, deepest path, longest segment, any case collisions and any reserved names. Done for 18 addons, using `release.json` to find each asset without the GitHub API
- [x] 1.2 Measure a real GitHub release list response for a large addon (RaiderIO) and the largest fixture response. RaiderIO: 690 KB for 100 releases; largest fixture: 324 KB
- [x] 1.3 Confirm or raise the 1 GiB, 50,000-entry, depth and API caps from the measurements, and record the figures in `design.md`

## 2. bw: bounded responses

- [x] 2.1 Write failing tests for `Download` and `DownloadFile` with a maximum: body over the maximum, `Content-Length` over the maximum, a lying `Content-Length`, no destination or temporary file left, nothing cached
- [x] 2.2 Add the maximum to `Download`, `DownloadFile`, `IDownloader` and the test downloaders, reading through a limited reader
- [x] 2.3 Make `FileCachingRequest` read and cache a body only within the cap carried in the request's context

## 3. strongbox: caps

- [x] 3.1 Add the caps as constants in `strongbox/src/limits.go` and pass them from every download call: zips, catalogues, host API responses, `release.json` and `.toc` files
- [x] 3.2 Write failing tests for the download-limits scenarios: a 60 MiB zip refused with the message and no zip left, a 37 MiB zip installed, a 20 MiB API response failing one addon's check while others are checked
- [x] 3.3 Make the scenarios pass, including the user-facing message for an oversized addon

## 4. Zip validation

- [x] 4.1 Write failing table tests, on entry lists and without zip files, for each new refusal:
  - declared total over 1 GiB
  - more than 50,000 entries
  - depth over 32 and a segment over 255 bytes
  - invalid UTF-8
  - a control character
  - each of `<>:"|?*`
  - each reserved device name, with and without an extension and in mixed case
  - a trailing dot and a trailing space
  - a case collision
- [x] 4.2 Implement the checks in `inspect_zipfile` and `valid_addon_zip_file`, keeping the three-name limit
- [x] 4.3 Write a test that builds a zip whose entry unpacks to more than it declares and check that extraction stops with an error
- [x] 4.4 Add a fuzz test over entry names: every name accepted by the checks, joined to an addons dir, stays inside it and contains none of the refused characters or names

## 5. Extraction

- [x] 5.1 Write failing tests: a symlink already in the addons dir pointing outside it (nothing written outside, install fails), and a `0o777` entry and a `0o700` directory extracted as `0o644` and `0o755` regardless of umask. Also a link inside the addons dir, a nested link, a linked file, and an install over a linked addon dir refused before anything is removed
- [x] 5.2 Rebuild `unzip_file` and `_unzip_file` on `os.OpenRoot`, `Root.Lstat`, `Root.Mkdir`, `Root.Remove`, `Root.OpenFile` and `Root.Chmod`
- [x] 5.3 Run `GOOS=windows go vet ./...` and a Windows build of strongbox. Both pass; the build uses `CGO_ENABLED=0`

## 6. Finish

- [x] 6.1 Run `./manage.sh test` with `DISPLAY` unset and the `revive` linter, and fix any failures
- [x] 6.2 Run the application and install RaiderIO (about 37 MiB) and an addon over 50 MiB from the catalogue. Confirm the first installs and the second is refused with the message and no zip left behind. Done as `Test_live__zip_cap` in `live_network_test.go`, with GW2_UI (84.9 MiB) as the addon over the limit
- [x] 6.3 Add a CHANGELOG entry (noting the 50 MiB cap and the new zip refusals) and commit
