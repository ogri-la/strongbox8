## Context

See proposal.md for the motivation, and `docs/security-review.md` (F6, F7, D6, D7, and "Size data").

- `http_utils.Download` reads the whole body with `io.ReadAll`. `DownloadFile` copies the whole body to a temporary file. `FileCachingRequest` dumps the whole response to the cache.
- `inspect_zipfile` computes `DecompressedSizeBytes` from the declared sizes and nothing reads it.
- `_unzip_file` checks each entry's name, joins it to the destination with `filepath.Join`, creates directories with `os.MkdirAll` and files with `os.OpenFile` using `f.Mode().Perm() | 0o600`.
- The `bw` and `strongbox` modules declare Go 1.26. `os.Root` has `Mkdir`, `OpenFile`, `Lstat` and `Chmod` (all since 1.25 or earlier), all refusing to leave the root or follow a symlink out of it.
- Addon zip sizes, from the catalogue builder's GitHub data: 50 MiB covers 99.0% of downloads. Unpacked sizes are not in that data.

## Goals / Non-Goals

**Goals:**

- Every byte read from the network is counted against a cap the caller chose.
- Extraction cannot write outside the addons dir, by name or through a link.
- Zips that would be unsafe on Windows, macOS or case-insensitive file systems are refused everywhere, so behaviour does not depend on the operating system.

**Non-Goals:**

- A compression ratio cap. There is no data to set one from. `archive/zip` already refuses an entry that unpacks to more than it declares, which makes the declared total a real upper limit, so the declared-size and entry-count caps cover zip bombs.
- The "large addon downloads" option and per-addon overrides (X2 in `docs/security-review.md`).
- Installing through a temporary directory (X3).

## Decisions

### Caps passed by the caller, counted with a limited reader

`Download(client, url, headers, max)` and `DownloadFile(client, url, path, headers, max)` refuse a `Content-Length` over `max`. They then read through `io.LimitReader(body, max+1)` and fail if more than `max` bytes arrive.

`FileCachingRequest` caches only a body it has read within a cap. It reads the response into memory through the same limited reader before dumping it, using a cap carried in the request's context, so the cache never holds more than the caller allowed. `IDownloader` passes the cap through, and the test downloaders apply it too.

- A request without a cap in its context, made outside `Download`, is not cached.
- A cap of zero or less is a programming error. No request is made.
- `Download` reads a cached body through the cap too. An entry cached under a larger cap is refused under a smaller one.
- The error wraps `http_utils.ErrTooLarge`, so strongbox recognises it with `errors.Is` and gives its own message. `http_utils.FormatSize` writes the cap as "50 MiB".
- `MapDownloader` records each request's cap in `RequestedMaxList`, so tests can check which cap a call site passes.

- Alternative considered: one global cap. Rejected: a 50 MiB cap on API JSON is far looser than needed, and a 16 MiB cap on zips is too tight.

### Strongbox's caps

They are constants in `strongbox/src/limits.go`, with values from the `strongbox/download-limits` spec:

- zips 50 MiB (D6);
- catalogues 32 MiB (the full catalogue is 4.4 MB);
- host API JSON 16 MiB;
- `release.json` and `.toc` 1 MiB.

During apply, the largest GitHub release list response among the fixtures, and a real one for a large addon (RaiderIO), are measured to confirm 16 MiB has a wide margin. The largest fixture is 324 KB, strongbox's own release list. RaiderIO's list of 100 releases was 690 KB on 2026-12-20, so 16 MiB has a margin of about 24 times.

GitLab blob responses hold a `.toc` file in base64, so they take the 1 MiB cap as well.

### Zip limits checked from the central directory

`inspect_zipfile` already reads every entry's header without extracting. It gains:

- the declared-total check (1 GiB);
- the entry count (50,000);
- path depth (32) and segment length (255 bytes);
- the name rules;
- case-insensitive collision detection, using a map from the folded path to the path first seen. Every directory a path passes through is compared, and only the shortest colliding paths are reported, so `A/Media/x` and `A/media/x` are reported as `A/Media` and `A/media`.

All are pure functions of the entry list (`zip_report`), tested without zip files. `valid_addon_zip_file` reports them with the existing three-name limit.

Reserved device names include `CONIN$`, `CONOUT$` and `COM`/`LPT` with the superscript digits `¹`, `²` and `³`, which Windows also reserves. A name is compared on the part before its first dot, with trailing spaces removed, so `NUL.tar.gz` and `con .lua` are caught. An empty path segment, as in `A//b`, is refused too. A declared total that overflows a 64-bit sum is treated as the largest size.

The 1 GiB and 50,000 values are checked during apply against the most-downloaded addons in the catalogue data that are under 50 MiB, by downloading them and reading their central directories. If any comes near a limit, the limit is raised and the new value recorded here before the spec is archived.

Measured on 2026-12-20, from the latest release of the 18 most-downloaded GitHub addons under 50 MiB that publish a `release.json`. No limit changes:

| measure | largest seen | limit |
|---|---|---|
| declared unpacked total | 147.7 MiB (LogTracker_CharacterData_EU) | 1 GiB |
| entries | 1,579 (RXPGuides) | 50,000 |
| path depth | 7 | 32 |
| longest segment | 53 bytes | 255 |
| compression ratio | 6.6 | none |

None had a case collision, a reserved name, a refused character, or a name that is not UTF-8. Six of the 18 recorded `0o755` on files.

### Extraction through `os.Root`

`unzip_file` opens the addons dir with `os.OpenRoot` and creates every directory and file through it. Each directory of an entry's path is checked once with `Root.Lstat`, created with `Root.Mkdir` when missing, and set to `0o755` with `Root.Chmod`. Each file is created with `Root.OpenFile(name, O_WRONLY|O_CREATE|O_EXCL, 0o644)` and set to `0o644` with `Chmod` on the open file, so neither the user's umask nor an existing file's mode changes the result.

`os.Root` refuses a path that leaves the root and refuses to follow a symlink out of it. It does follow a symlink that stays inside the root, which the spec does not allow, so a directory or file that `Root.Lstat` reports as a symbolic link stops the extraction. The `Lstat` check leaves a window before the write, but `os.Root` still confines that write to the addons dir. The existing name checks stay as a first line, with errors that name the offending entry.

`execute_install` removes the addons being replaced before it extracts. So `install_zip` checks, after planning and before anything is removed, every existing path the zip writes (`blocked_paths`): each directory the zip passes through must be a directory, each file it writes must be absent or a regular file, and none may be a symbolic link. A refusal there changes nothing. Paths beneath a top-level directory the plan removes are not checked, so an update may turn a directory of the previous version into a file. The top-level directory itself is checked. A directory that another addon shares is kept by `remove_addon`, so it is checked beneath like any other. An addon developer's linked checkout is never removed or written through.

An existing file is removed with `Root.Remove` and created again with `O_CREATE|O_EXCL`, rather than truncated. A hard link to a file outside the addons dir therefore keeps its contents and mode.

On Windows, `Lstat` reports a junction as an irregular file, not a symbolic link. Directories are therefore checked with `Mode().Type() != fs.ModeDir`, which refuses a junction as "not a directory".

A downloaded zip whose install is refused is deleted, as a zip that fails validation is.

- Alternative considered: `os.Root` alone. Rejected: it follows symbolic links inside the addons dir, so an addon could be written into another addon's directory.

### Declared size enforced during extraction

`archive/zip` returns an error when an entry produces more bytes than its declared size. A test builds such an entry and checks that the error stops extraction, so the behaviour is pinned if the library changes.

## Risks / Trade-offs

- [An addon users rely on is over 50 MiB] → 1% of downloads, mostly voice packs, until X2's option exists. The error says the addon is larger than strongbox allows.
- [A real addon has paths differing only by case, or a Windows-reserved name] → Such a zip already breaks on Windows and macOS. Checked against the popular-addon sample during apply.
- [`os.Root` behaves differently on Windows] → It is part of the standard library on all platforms. `GOOS=windows go vet` and build run as a gate. `strongbox` builds for Windows with `CGO_ENABLED=0`, so the gate is a full build.
- [An addon developer links a checkout into the addons dir] → strongbox refuses to install over it, naming the link. This is intended: the checkout is not strongbox's to replace.
