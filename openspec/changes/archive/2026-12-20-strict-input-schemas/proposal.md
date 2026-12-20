## Why

Strongbox's schemas check that fields are present, not what is in them (F4, F9 and F11 in `docs/security-review.md`).

- A `source-id` from a catalogue, an nfo file or a `.toc` `X-Github`/`X-Website` value goes straight into authenticated GitHub API URLs. `..` segments and percent-decoded `?` are accepted.
- Catalogue fields have no length or character rules beyond the description's.
- nfo files are checked loosely on read. A hand-edited or copied `.strongbox.json` can name any source. Users have edited nfo files to change strongbox's behaviour.
- `.toc` contents and directory names are raw bytes that may not be valid UTF-8 (F2, boundary side).

Strictness over leniency is already the rule in strongbox 8: input that cannot be classified is discarded, not guessed at (D2, D4, D8, D12).

## What Changes

- Every source has a `source-id` grammar, checked wherever a source ID is accepted: catalogues, the user catalogue, nfo files, `.toc` files, URLs given by the user, and host responses.
  - GitHub: `owner/repo`.
  - GitLab: two or more path segments.
  - WoWInterface: a positive integer.
- URLs taken from input (catalogue `url`, `.toc` `X-Website`/`X-Github`, the import URL, catalogue location sources):
  - must use HTTPS;
  - `http://` on a known host is converted to `https://`;
  - user info and ports are refused;
  - the query and fragment are removed.

  URLs strongbox builds itself are not affected.
- **BREAKING:** catalogue entries must also meet field rules:
  - lengths for `name`, `label`, `url`, `description` and tags;
  - no control characters except tabs and line breaks in `description`;
  - `source` must be a supported host;
  - `source-id` must match its grammar;
  - `url` must be on its source's web host.

  An entry that fails is discarded, as now. The user catalogue, including one imported from strongbox 7, is read with the same rules.
- **BREAKING:** nfo data is read with the schema used to write it. An nfo file that fails is never deleted. Its addon is now ignored implicitly, with the reason shown, instead of being treated as unmanaged and losing its ignore and pin flags.
- nfo entries naming a host that no longer exists (CurseForge, Tukui) are recognised by their own strict schema:
  - an addon whose own entry names such a host is ignored implicitly, with the reason shown;
  - when strongbox next writes the file, such entries are rewritten as grouping-only entries that keep their flags.
- `.toc` contents are converted to valid UTF-8 when read. An addon directory whose name is not valid UTF-8, or contains control characters, is skipped with a WARN.
- Fuzz tests for the catalogue, nfo, `.toc` and URL parsers.

## Capabilities

### New Capabilities

- `strongbox/input-validation`: source ID grammars, rules for URLs taken from input, UTF-8 text, and addon directory names.

### Modified Capabilities

- `strongbox/catalogue`: catalogue validation gains field rules.
- `strongbox/nfo-files`:
  - nfo data is validated on read as on write;
  - legacy-host entries get their own schema and are migrated on write;
  - invalid nfo files make their addon ignored.
- `strongbox/installed-addon-loading`: addons with legacy-host or invalid nfo data are ignored implicitly.
- `strongbox/user-catalogue`: entries are validated as catalogue entries.

## Impact

- `strongbox/src`:
  - `catalogue.go`, `nfo.go`, `specs.go`, `toc.go` and `addon.go`
  - `source.go`, `github_api.go`, `gitlab_api.go` and `wowinterface_api.go`
  - `settings.go` and `inspect.go`
- Tests: table tests from real catalogue data, fuzz tests for each parser, and nfo fixtures for every legacy host.
- The first task reads the files the review did not: `settings.go`, `protect.go`, `match.go`, `addons_dir.go` and bw's `core.go`, `form.go` and `validators.go`. Any input they accept is brought under these rules.
