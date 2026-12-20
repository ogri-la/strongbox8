## Why

Nothing strongbox downloads or extracts has a size limit (F6 in `docs/security-review.md`).

- `Download` reads whole responses into memory, the cache writes them whole, and `DownloadFile` streams catalogues and zips to disk without a cap.
- The zip's declared unpacked size is computed and ignored, so a small zip can fill the disk.

Extraction has gaps too (F7):

- files keep the permission bits recorded in the zip, including executable and world-writable;
- writes follow symlinks already present in the addons dir;
- names that are unsafe on Windows or case-insensitive file systems are accepted, although Windows builds ship.

Decisions D6 and D7 set the limits and the extraction rules.

## What Changes

- HTTP responses and file downloads have a size cap given by the caller. The bytes are counted as they arrive, not taken from `Content-Length`. A response that exceeds its cap fails, leaves no file and is not cached.
- **BREAKING:** strongbox's caps:

  | download | cap |
  |---|---|
  | addon zips | 50 MiB, covering 99% of downloads in GitHub catalogue data |
  | catalogues | 32 MiB |
  | host API responses | 16 MiB |
  | `release.json` and `.toc` files | 1 MiB |

- **BREAKING:** zip validation also refuses a zip:
  - whose declared unpacked size is over 1 GiB;
  - that has more than 50,000 entries;
  - that has a path deeper than 32 segments or a segment longer than 255 bytes;
  - that has a name that is not valid UTF-8 or contains a control character or any of `<>:"|?*`;
  - that has a name that is a reserved Windows device name or ends in a dot or a space;
  - that has two entries whose paths differ only by case.
- An entry that unpacks to more than its declared size stops the extraction.
- Extraction writes only inside the addons dir, refusing to follow any symlink, using `os.Root` from the standard library.
- Extracted files are created with mode `0o644` and directories with `0o755`, whatever the zip records.

## Capabilities

### New Capabilities

- `strongbox/download-limits`: the size caps strongbox sets for each kind of download.

### Modified Capabilities

- `bw/http-cache`: responses and downloads are bounded by a cap given by the caller.
- `strongbox/addon-installation`: zip validation gains size, count, depth and name rules, and extraction is confined to the addons dir with fixed modes.

## Impact

- `bw/http_utils/http_utils.go`: `Download` and `DownloadFile` take a maximum size. `FileCachingRequest` stops reading at the cap.
- `bw/core/http.go`: `IDownloader` passes the cap through.
- `strongbox/src/zip.go`:
  - `inspect_zipfile` and `valid_addon_zip_file` gain the new checks;
  - `unzip_file` and `_unzip_file` are rebuilt on `os.Root`.
- `strongbox/src/install.go`, `catalogue.go`, `github_api.go`, `gitlab_api.go`, `wowinterface_api.go`, `selfupdate.go` and `source.go` pass their caps.
- Tests: zip fixtures for each refusal, generated in tests; a fuzz test of zip entry names; a test that `archive/zip` refuses an entry larger than declared.
