# Security review: strongbox 8

Branch `security-pass`, 2026-12-20.

The findings and decisions of the security review. Work that is deferred does not happen
on this branch.

Identifiers are stable so OpenSpec changes can refer to them:

- `F` findings
- `D` decisions
- `X` deferred work
- `A` ADR dot points
- `C` the OpenSpec changes that address the findings

## Threat model

Two entry points for hostile input:

1. remote data: catalogues, host API responses (GitHub, GitLab, WoWInterface),
   `release.json` files, `.toc` blobs fetched from hosts, and the zips themselves.
2. addons on disk: `.toc` files, `.strongbox.json` (nfo) files and directory and file names,
   whether installed by strongbox, copied in by hand or edited by the user.

A catalogue only passes on content. It may be honest, but its labels and descriptions were
written by addon authors, and they are untrusted.

```
 UNTRUSTED                        STRONGBOX 8 + BW                                USER'S MACHINE
 catalogue JSON ─https, unsigned─▶ parse_catalogue ──┐
 host APIs, release.json, .toc ──▶ SourceUpdate ─────┼─▶ Result ─▶ ItemMap() ─▶ Tcl eval ─▶ exec   F1
                                   DownloadURL ──────┼─▶ DownloadFile ─▶ addons dir/*.zip          F5, F6
 addon .zip ─────────────────────▶ inspect_zipfile ──┴─▶ unzip ─▶ addons dir ─▶ .toc / nfo
                                                                  └─ reload ─▶ source-id ─▶ api.github.com + token   F4
```

## Findings

Severity is the review's estimate. "Verified" means it was shown to happen; "read" means it
was found by reading the code only.

### F1 critical: Tcl command injection (verified against a copy of the format string)

- atk `Tablelist.RowConfigureText` (`tk/tablelist.go:1000-1006`, atk `master` `9a38abe`)
  wraps each cell in `{%v}` without escaping and passes the result to `eval`.
- It is called by `bw/ui/gui.go:1657` every time a row is redrawn.
- Cell values are `ItemMap()` values:
  - catalogue `label` and `description`
  - `.toc` `Notes` and `X-Website`
  - addon directory names
  - filenames shown by the filesystem provider
- The update check at startup redraws every installed addon's row. A `.toc` in an installed
  addon can therefore run commands at every launch without the user doing anything.
- `tclsh` was given the same format string with the value `x}} ; puts INJECTED-COMMAND-RAN ;#`,
  and the second command ran. On 2026-12-20 atk's own tests reproduced it: the payload set
  `::pwned` through `RowConfigureText`, `RowConfigure`, `ColumnConfigure` and others.
- Inserting a new row (`InsertChildList`) quotes each cell, but wraps the quoted cells in
  braces; the payload makes it fail with a Tcl error. `MessageBox`, `SetText`, `SetTitle`,
  menus, `ComboBox` and `ListBox` pass text through Tcl variables. Those are safe.
- `RowConfigure` interpolates `{%v}` the same way, but today its values are colours from code.
- atk has 267 `Sprintf` interpolations into Tcl. Most are numeric, but they have not all
  been audited.

### F2 high: invalid UTF-8 crashes the GUI (read)

- In atk `tk/quote.go:34-38`, an invalid byte arrives as `r == utf8.RuneError` with
  `size == 1`. The code then indexes `lowerhex[r>>4]`, which is index 4095 of a 16-character
  string, and panics.
- Nothing in strongbox converts text to valid UTF-8. `.toc` contents and filenames are raw
  bytes; `encoding/json` already replaces invalid UTF-8.
- A single Latin-1 byte in a `.toc` would crash the GUI when the addons dir loads, at every
  startup.

### F3 medium, not exploitable today: redirects keep every header (read)

- `bw/http_utils/http_utils.go:228-247` follows 301/302 redirects itself and copies every
  header, including `Authorization`, to any host and any scheme, including HTTPS to HTTP.
- This bypasses Go's client, which removes credentials when a redirect leaves the original
  host.
- The token is only sent to `api.github.com`, which redirects only within GitHub, so it does
  not leak today.

### F4 medium: `source-id` has no grammar (read)

- It comes from the catalogue, from nfo files (checked loosely on read, see F9) and from
  `.toc` `X-Github`/`X-Website`.
- `github_source_id_from_url` accepts `..` segments and a percent-decoded `?`.
- It is interpolated into authenticated `api.github.com` URLs (`github_api.go:53, 340`) and
  into WoWInterface URLs (`wowinterface_api.go:300-307`).
- An addon author or a catalogue entry can steer authenticated GET requests to other GitHub
  API paths. No way to get the responses back was found.
- `X-WoWI-ID` is already required to be numeric.

### F5 medium: no host or scheme allow-list for outgoing requests (read)

- `DownloadFile` and `Download` accept any URL.
- The download URL comes from the host's API response:
  - GitHub: `browser_download_url`, set by GitHub.
  - WoWInterface: built by strongbox.
  - GitLab: link URLs written by the project owner. Zip links are restricted only by
    GitLab's `external` flag.
- The GitLab `release.json` link has no restriction at all (`gitlab_api.go:113-115, 135`).
  Any GitLab project owner can make strongbox GET any URL, including the LAN and localhost.
- Catalogue locations in settings accept `http://`.
- The import feature already accepts only GitHub, GitLab and WoWInterface URLs
  (`ParseAddonURL`), and catalogue entries carry no download URL.

### F6 medium: no size limits (read)

- `Download` reads the whole response into memory (`io.ReadAll`, `http_utils.go:308`).
- The cache writes whole responses with `DumpResponse`.
- `DownloadFile` has no cap, for catalogues or for zips.
- `DecompressedSizeBytes` is calculated (`zip.go:81`) but never checked. The number of
  entries is unlimited.
- Result: a zip bomb, or a response that fills memory or disk.

### F7 low: gaps in extraction (read)

- Files keep the permission bits recorded in the zip (`zip.go:219`): executable and
  world-writable bits survive.
- Writes follow symlinks already in the addons dir. Only symlink entries in the zip are
  refused.
- Windows names are not rejected: a `:` after index 1 (alternate data streams), reserved
  device names, and segments ending in a dot or a space. Paths that differ only by case are
  not detected either. Windows builds are shipped.

### F8 low, by design: a zip can replace other addons' directories

`install.go:134-139`. Addons bundle other addons, sometimes at other versions, so the
overwrite is intended. The overwrite is recorded so the replaced addons can be installed
again later. The effect stays inside WoW. See X3.

### F9 low: nfo files are checked loosely on read (read)

- `valid_nfo_for_read` checks only `group-id` and the game track.
- A `.strongbox.json` copied in with an addon, or edited by a user, can name any `source` and
  `source-id`. Users have edited nfo files by hand in the past to change strongbox's
  behaviour.
- Nfo files that name hosts which no longer exist do still exist. The developer's own addons
  dirs (test and edge-case addons, not typical of users) hold CurseForge and Tukui nfo files.
  Apart from the source, their shape is the same as current nfo data.
- When an nfo fails to load, the addon is still loaded, without nfo data and with a WARN
  (`addon.go:781-785`). It stays visible, but loses its grouping and its ignore and pin
  flags.

### F10 hardening: development tools in release builds (read)

- At startup the GUI always evaluates Tcl from `DataDir()/tcl-tk`: `theme-editor.tcl`,
  Tablelist through `auto_path`, and `patches.tcl`.
- The theme editor is told to treat the working directory as the repository it saves Tcl
  source files into (`gui.go:1844-1900`).
- The scripts are written again from the copy built into the binary at each start, so
  anything planted there does not survive a restart.
- Any future bug that lets strongbox write into the data dir would become code execution.

### F11 information (read)

- Catalogue entries are only checked for presence:
  - `url`, `name`, `label` and `tag-list` have no length or character rules.
  - `source` is not checked against the supported hosts until install.
  - Only `description` is truncated.
- `GITHUB_TOKEN` is read from the environment on every request (`github_headers`).
- The cache does not contain the token: 0 of 123 cache files hold anything like a token,
  because `DumpResponse` writes only the response. Data fetched with the token is cached
  with mode `0o644`.

### Already sound

- **Zip paths:** entries are checked before extraction; `..` and symlink entries are
  refused; the check runs again for each entry during extraction.
- **Removal:** `check_removable` uses `Lstat`, refuses symlinks and paths outside the
  addons dir, and reads the nfo again just before deleting.
- **No self-update:** strongbox never replaces its own binary.
- **No network listener.**
- **Services** are chosen by the Go type of the selected items, never by data.
- **The token** is never sent to download, `release.json` or `.toc` hosts.
- **Nfo writes** are validated with zog.
- **Downloads** go to a temporary file and are moved into place only once complete.

## Decisions

### D1 atk: safe by default, `Unsafe*` by name

- The interface of our atk fork assumes its input is not escaped, and escapes it.
- A function that does not escape is named `Unsafe*` and documents why it is unsafe. The
  raw script `Eval` becomes `UnsafeEval`.
- Where a function is needed both ways, both are provided:
  - `RowConfigureText` escapes.
  - `UnsafeRowConfigureText` does not, and says why.
- A call to `Unsafe*` from bw or strongbox is a red flag, found mechanically with grep. It
  is allowed only after its inputs are made safe.
- Implementation option: pass arguments with `Tcl_EvalObjv`, so they are data from the start
  and need no escaping.
- We keep maintaining our own fork; the original atk author does not respond.

### D2 UTF-8 only

- Text is converted to valid UTF-8 where it enters the system.
- Strings passed to Tcl/Tk are checked and converted again in atk.
- `utf8.ValidString` is cheap, and `strings.ToValidUTF8` allocates only when it changes
  something.

### D3 headers on redirect: an allow-list

- Same host: keep `Authorization`, `Accept` and `User-Agent`.
- New host: keep only `Accept` and `User-Agent`.
- A redirect from HTTPS to HTTP is refused.
- Option: stop following redirects in the cache transport and cache at the client level, so
  Go's own rules apply.

### D4 stricter URLs and source IDs

- A valid URL has no query and no fragment. They are removed during parsing.
- Every source has a `source-id` grammar, checked against the decoded path:
  - GitHub: `owner/repo`.
  - GitLab: path segments.
  - WoWInterface: digits.
- A source ID given as a URL follows the same rules.
- Known edge case: two addons may then share an identifier where a URL is used as one
  (catalogue `url`, group IDs).

### D5 HTTPS only, known hosts only

- HTTP is not supported. `http://<known host>` is converted to `https://`; any other `http://`
  URL is refused.
- Outgoing requests go only to known hosts, listed per source, including the hosts that
  downloads redirect to. Record those redirect chains from real requests as test fixtures.
- Any future feature that relaxes this must do so explicitly. The breaking major version
  allows it.

### D6 download size cap: 50 MiB

- Weighted by downloads, 50 MiB covers 99.0% of downloads. 83 of 4,553 GitHub addons are
  over it, mostly voice and audio packs.
- Considered and rejected:
  - 15 MiB, the 95th percentile by addon count: it covers 81.5% of downloads and blocks
    RaiderIO, RXPGuides, DBM and AllTheThings.
  - 25 MiB: it covers 86.8% of downloads and blocks RaiderIO (37.4 MiB, 10.1% of all
    downloads).

- The bytes are counted while streaming; `Content-Length` is not trusted.
- Caps on unpacked size, compression ratio, entry count and path depth are set in C5. The
  zips on the developer's machine are test and edge cases, not typical addons, so the ratio
  needs a representative sample, for example popular addons from the catalogue.
- Responses held in memory get caps by type.

### D7 extracted files

- File modes are normalised: files `0o644`, directories `0o755`. Executable and
  world-writable bits are removed.
- Writes are confined to the addons dir with `os.Root`.
- Filenames are checked for portability: Windows-specific names, and paths that differ only
  by case.

### D8 nfo data is parsed and validated as strictly as any other input

- Reading and writing use the same schema.
- Nfo data for hosts that no longer exist (CurseForge, removed 2022-02-01; Tukui, removed
  2023-06-01) is recognised by its own strict schema. It is read but never written.
- Its directories stay grouped by `group-id` and keep the user's `ignore?` and
  `pinned-version` flags.
- The addon is ignored implicitly, the way directories under version control are, and the
  reason is shown. Strongbox leaves it alone until the user stops ignoring it.
- Strongbox has no "disable addon" feature; "ignore" is the state meant.

### D9 the GitHub token

- Read from the environment once, at startup.
- Held by the transport and sent only to `api.github.com`.
- Never put into app state and never logged.
- The cache directory is `0o700`.

### D10 the theme editor does not ship in releases

- A build tag covers both its Go code and the `//go:embed` of `theme-editor.tcl`.
- It needs more work, or replacing.

### D11 GitLab support stays

- GitLab `release.json` and zip links are subject to the same host allow-list as everything
  else (D5).

### D12 catalogue signing is wanted

- Catalogue signing is deferred, see X1.
- The user catalogue is local and cannot be signed. It is validated on read with the same
  strict schema as any catalogue, including what was imported from strongbox 7.

## Deferred (not on this branch)

### X1 catalogue signing

- An ed25519 key held in the CI secrets of the catalogue builder, with the public key built
  into strongbox and checked with `crypto/ed25519`.
- Still open: user-added catalogue locations, key rotation, and what happens when the
  signature check fails.

### X2 option "large addon downloads"

- Off by default. When on, the cap rises from 50 MiB to 150 MiB, covering the 99th
  percentile by addon count.
- Addons over 150 MiB need a confirmation.
- A per-addon override with confirmation.

### X3 install through a temporary directory

- As layday/instawow does: unzip to a temporary directory, analyse, ask for confirmation,
  then replace, with rollback.
- Would also improve restoring the addons a bundle overwrote (F8).

### X4 install but disable

- Quarantine an addon, for example in `./disabled/<id>`, until the user confirms it.
- Includes deciding whether to refuse zips containing executables (`.exe`, `.dll`, `.so`,
  `.sh`, `.bat`, `.ps1`).

## ADR dot points (`docs/ADR/001--security.md`, for the user to write)

### A1 untrusted input

Every input from outside the binary is untrusted:

- remote data: catalogues, host APIs, `release.json`, zips
- files on disk: `.toc`, nfo files, file and directory names, the user catalogue, settings

It is parsed at the boundary, validated against a schema, and rejected rather than repaired.
Text is converted to valid UTF-8 there.

### A2 data never becomes code

- Data reaches the GUI toolkit only through interfaces that escape it.
- An interface that does not escape is named `Unsafe*`, documents why, and is used only once
  its inputs are made safe.
- Code is loaded only from the binary. Development tools are not part of release builds.

### A3 outgoing requests

- HTTPS only.
- Only hosts on an allow-list kept per source.
- A redirect must also stay on the allow-list.
- Any relaxation is explicit.

### A4 credentials

- Read once, at startup.
- Sent only to the host they belong to.
- Never forwarded to another host, written to disk, put into app state or logged.

### A5 bounded resources

Every download, response, archive and extraction has a limit.

### A6 the filesystem

- Writes are confined to the directory they belong to.
- File modes are normalised, and filenames are portable.
- Deletions are refused unless the target is plainly inside the addons dir.

### A7 strictness

Input that cannot be classified is discarded, and the user is told, rather than guessed at.
Nfo data and the user catalogue are held to the same standard as remote data.

### A8 tests

Every policy has tests that keep it from regressing. Where the input space is large, fuzz
or property tests are used: escaping round-trips, hostile zip entry names, hostile catalogue
entries.

## Size data

Source: `github-wow-addon-catalogue--fix-weakness/addons.json`, 4,713 GitHub addons, 4,553
with sizes. The sizes are download (compressed) sizes; WoWInterface and GitLab are not
covered.

| percentile | largest flavour per addon | per addon and flavour |
|---|---|---|
| p50 | 0.12 MiB | 0.14 MiB |
| p80 | 0.86 MiB | 0.93 MiB |
| p95 | 13.55 MiB | 15.10 MiB |
| p99 | 118.15 MiB | 72.69 MiB |
| p99.9 | 750.35 MiB | 521.73 MiB |
| max | 1,289.53 MiB | 1,289.53 MiB |

The tail is voice and audio packs, which barely compress.

## OpenSpec changes

In recommended order: C1 first, because F1 is the only path to running code.

| change | addresses | scope |
|---|---|---|
| C1 `atk-safe-interface` | F1, F2 (atk side), D1, D2 (atk side) | atk escapes by default; `Unsafe*` naming; argument passing; fixes to `RowConfigureText` and `quote_rune`; audit of string interpolation; UTF-8 check at the Tcl boundary; bw call sites moved over; Xvfb regression tests with the injection payload and invalid UTF-8; property test for the escaping round-trip |
| C2 `theme-editor-dev-only` | F10, D10 | build tag on the Go code and on the embed; release builds without it |
| C3 `network-egress-policy` | F3, F5, F11 (token), D3, D5, D9, D11 | HTTPS only, converting known hosts; host allow-list per source, including redirect targets; header allow-list on redirect; token read once, scoped to `api.github.com`; cache dir `0o700`; catalogue locations HTTPS only |
| C4 `strict-input-schemas` | F2 (boundary), F4, F9, F11 (catalogue), D2, D4, D8, D12 (user catalogue) | `source-id` grammar per source; URL rules; catalogue entry shapes; user catalogue validated on read; nfo strict on read, with legacy-host addons ignored implicitly; UTF-8 conversion of `.toc` files and filenames; fuzz tests for catalogue and nfo |
| C5 `bounded-addon-installation` | F6, F7, D6, D7 | 50 MiB cap counted while streaming; memory caps by response type; caps on unpacked size, ratio, entries and depth; extraction through `os.Root`; normalised modes; portable filenames; fuzz tests for zip entry names |

C2 to C5 do not depend on each other. C3 and C4 both touch URLs; whichever comes second
builds on the first.

## Applied

C1 to C5 are applied, verified and archived under `openspec/changes/archive/2026-12-20-*`.
This branch builds only with the atk branch `security-pass`. `./manage.sh setup` clones atk
`master`, which does not have these changes.

### C1 `atk-safe-interface`

- atk commits on branch `security-pass`:
  - `1f2abff` escapes every value placed in a script, converts text to valid UTF-8 and
    renames the script functions `Unsafe*`
  - `8cd54c9` adds typed `Tablelist` and `Menu` methods for the scripts bw built itself
  - `3af5329` moves the audit to a package that needs no display, and sets the Tcl library paths through variables
  - `21f2138` adds `Tablelist.SelectionClearRange`, and passes the focus window, file dialog types and callback errors to Tk as data
- `atk/SECURITY.md` lists the 94 functions the audit found and the outcome for each.
- bw had 22 calls to the interpreter's `Eval*` functions. 10 interpolated row keys, column
  numbers or menu states and now use typed methods. The other 12 hold constants, widget
  ids, numbers or quoted paths, are named `Unsafe*` and have a comment saying so.

### C2 `theme-editor-dev-only`

- The theme editor's Go code and its embedded Tcl are built only with `-tags themeeditor`.
  A release build holds none of the editor's commands.

### C3 `network-egress-policy`

- Redirect chains recorded from the real hosts are in
  `strongbox/src/testdata/redirect-chains.json`. A test checks that every hop is on its
  source's host list.
- `objects.githubusercontent.com` is not allowed. No recorded chain uses it.
- The live install test, `go test -tags livenetwork -run Test_live ./src/` in `strongbox/`,
  installs one addon per source through the real hosts.

### C4 `strict-input-schemas`

Files the review did not read (`settings.go`, `protect.go`, `match.go`, `addons_dir.go`,
bw's `core.go`, `form.go` and `validators.go`) were surveyed:

1. An addons directory added from the GUI was only checked to exist. A relative path was
   used for the session. Fixed: it must be absolute.
2. Source IDs had no grammar. A source ID from nfo data or a match went into GitHub API
   URLs. Fixed: every source ID is checked, and no request is made for one that fails.
3. The strongbox 7 user catalogue was copied over unchecked. Fixed: it is read with the
   catalogue's field rules.
4. Catalogue location names and labels were only checked to be non-empty. Fixed: they
   follow the catalogue's `name` and `label` rules.
5. The addons directory's `file://` link was not escaped. Fixed.
6. Not fixed, recorded:
   - `bw/core/validators.go` `IsFilenameValidator` accepts `..` and separators. Nothing
     uses it.
   - `DirIsWriteableValidator` checks the owner write bit, not the current user.
   - validators check at validation time, so a path can change before it is used.
   - an addons directory may be `/` or a symbolic link.

### C5 `bounded-addon-installation`

1. Measured the latest release of the 18 most-downloaded GitHub addons under 50 MiB. The largest declared 147.7 MiB unpacked and 1,579 entries, so the 1 GiB and 50,000 limits stand. Figures are in `openspec/changes/archive/2026-12-20-bounded-addon-installation/design.md`.
2. Six of those 18 zips record `0o755` on files. Extraction now gives every file `0o644`.
3. Extraction followed symbolic links already in the addons dir, inside or outside it. Tests for each case failed before the fix.
4. `os.Root` alone still follows a symbolic link that stays inside the addons dir. Each path segment is also checked with `Root.Lstat`.
5. The install removes the addons it replaces before it extracts. Every existing path the zip writes through is therefore checked for links before anything is removed. Paths below a directory the install removes are not checked, so an update may change a directory into a file.

## Residual findings

Verification found these and they are not fixed on this branch.

### C1

- The Xvfb tests send the hostile text through table cells only. Menu, combobox and entry
  text is covered by the static audit, not by a test.
- Some typed `Tablelist` and `Menu` methods are covered by the static audit only.
- The error text of a failed Tcl callback is not converted to valid UTF-8.
- The audit treats a value from a widget's `Id()` as safe.

### C2

- No test inspects a release binary for the editor. A manual `strings` check found none of
  the editor's commands.

### C3

- S1: the cache stores the final response of a redirect under the original URL. A cached
  read checks only the original URL, not the redirect hosts, against the current host list.
- S5: `FileCachingRequest` allows every URL when `Allow` is nil, and uses
  `DefaultTransport()` when `Next` is nil. A wiring mistake turns the host check off with no
  error. This is the one residual that a follow-up change should fix: fail closed.

### C4

- A `.toc` value that holds a percent-encoded `?` passes through `coerce_toc_data`.
- The legacy nfo shape is matched with a regular expression, not a schema.
- Legacy nfo data with `ignore?: false` is accepted.

### C5

- Two entry names that differ only in Unicode normalisation are not detected as a
  collision. macOS treats them as one name.

### Invalid nfo files

An addon whose nfo file is invalid is ignored, and every operation that changes the file is
refused: remove, ignore, pin, stop ignoring, and a zip install over it. Strongbox does not
delete the file, so the user must remove it by hand. Strongbox has no recovery path for it.
