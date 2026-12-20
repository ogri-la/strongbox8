## Context

See proposal.md for the motivation, and `docs/security-review.md` (F2, F4, F9, F11, D2, D4, D8, D12).

**Where input enters today:**

- `parse_catalogue` checks presence (`catalogue_addon_required`) and game tracks. The user catalogue is read through it too.
- `parse_nfo_file` uses `valid_nfo_for_read`, which checks only `group-id` and the game track. The write path validates with zog (`specs.go`).
- `.toc` files are read with `os.ReadFile` into a Go string, without converting to UTF-8. `X-WoWI-ID` is required to be numeric; `X-Github`/`X-Website` go through `github_source_id_from_url`.
- `ParseAddonURL` and each source's `ParseURL` take the import URL; `with_scheme` adds `https://` when there is no scheme.
- Host responses give source IDs back, for example GitHub's `html_url` and GitLab's `path_with_namespace`.

**What real data looks like:**

- The full catalogue (12,003 entries on 2026-12-20, kept as `testdata/catalogues/full-catalogue.json.gz`): every `source-id` matches the grammars. 5 entries are duplicates, discarded by the existing duplicate rule, and every `url` equals `https://github.com/<source-id>` or `https://www.wowinterface.com/downloads/info<source-id>`.
- No `url` has a query or fragment.
- `label` is at most 95 characters, `name` at most 92, and `url` at most 79.
- 72 descriptions contain tabs or line breaks.
- 74 names start with `-` or `$`.
- There are at most 16 tags, each at most 27 characters.
- strongbox 7 nfo files use exactly the keys in the nfo shape, and use the sources `github`, `gitlab`, `wowinterface`, `curseforge` and `tukui*`. Legacy-host entries occur on their own and beneath current entries in a stack.

## Goals / Non-Goals

**Goals:**

- Each kind of input has one validating parser, and a value that fails is refused where it enters.
- One `source-id` grammar function and one input-URL function, shared by every parser.
- Losing an nfo file to validation never removes the protection the user set on an addon.

**Non-Goals:**

- Changing `group-id` values. They are opaque identifiers, compared as they are. Normalising them would stop `plan_install` from recognising the previous version of an installed addon.
- Validating URLs strongbox builds itself, such as `getfile.php?id=` and `?per_page=`, or URLs in host responses that are only fetched. Those are covered by the allow-list in `network-egress-policy`.
- Rejecting the 74 catalogue names that start with `-` or `$`. Names are slugs made by the catalogue builder and are made safe again before use in file names.

## Decisions

### Shared pure validators in `strongbox/src/validate.go`

- `valid_source_id(source, id) error` applies the grammar table in the `strongbox/input-validation` spec. A pre-compiled regular expression per source, plus the explicit `.`/`..` check for GitHub repositories.
- `parse_input_url(raw) (*url.URL, error)` enforces HTTPS, converts `http` to `https` on known hosts, refuses user information and ports, removes the query and fragment, and checks percent-decoded path segments.
- `valid_text(s, max, allow_breaks) error` checks length in characters and control characters.

`github_source_id_from_url`, GitLab's `ParseURL` and WoWInterface's `ParseURL` take their path segments from `parse_input_url` and then apply `valid_source_id`. Each host's `FindAddon` and `ExpandSummary` refuse a source ID that fails, so no request is made from one.

- Alternative considered: zog schemas for every rule. zog is already used for nfo writes and stays there. Plain functions are used for grammars and URLs because they are shared by JSON parsing, `.toc` parsing and URL parsing, which do not all go through zog.

### nfo: one schema for read and write, plus a legacy variant

`parse_nfo_file` validates each object against the write schemas (`_nfo_schema`, `_nfo_just_grouped_schema`), an ignore-only check and a new legacy schema. All are given the source ID grammar and the text rules. Keys are first checked exactly, at the top level and in each source map: a key outside the shape, a key in another case such as `Source`, or a key given twice makes the object invalid. `encoding/json` alone matches keys regardless of case and keeps the last of two. The object is then decoded with `json.Decoder.DisallowUnknownFields`.

A legacy object is kept in the `NFOFile` stack with a `Legacy` marker, so `group-id`, `primary?`, `ignore?` and `pinned-version` keep working. Its source and source ID are not used. `marshal_nfo_file` writes a legacy object as a grouping-only object with those four keys, so every write passes validation. That makes stop-ignoring, pinning or removing a legacy addon work.

### Fail closed for invalid nfo files

Today an invalid nfo file is treated as absent, which makes the addon unmanaged and drops its ignore and pin flags. With stricter reading more files will be invalid. Treating them as absent would expose addons the user had protected to updates and overwrites.

An invalid nfo file therefore makes its addon ignored implicitly, with a reason naming the file. `InstalledAddon` gains an `NFOInvalid` field, and the implicit-ignore check and `ignored_reason` read it.

`plan_install` refuses any install whose zip writes a directory holding an invalid nfo file, whatever `InstallOpts` allows. Without this, installing from a zip the user chose, which overwrites ignored addons, would replace the file.

- Alternative considered: keep "treated as absent". Rejected for the reason above.

### Compound game tracks in strongbox 7 nfo data

Strongbox 7 could install an addon under a compound game track, `retail-classic` or `classic-retail`. It is read as its first game track. The write schema accepts only live game tracks, so reading it unchanged would make every later write of that nfo fail.

### Addons described by host responses

GitHub's and GitLab's `FindAddon` build a catalogue entry from the host's response, such as GitLab's `path_with_namespace` and `web_url`. The entry is checked with the catalogue's field rules before it is returned, so a response cannot put an entry into the user catalogue that would be discarded when the user catalogue is next read.

### Implicit-ignore reasons are shown

The existing implicit-ignore reasons (version control, `@project-version@`) and the two new ones (legacy host, invalid nfo) are logged at INFO when an addons dir loads, and reported by `inspect.go`. No new GUI element is added.

Changed after archiving: the reasons are logged at DEBUG, as INFO repeated them on every load. An invalid nfo file is also logged at WARN.

### UTF-8 at the boundary

- `.toc` contents pass through `strings.ToValidUTF8(s, "�")` before parsing.
- JSON inputs need nothing: `encoding/json` already replaces invalid UTF-8 in strings.
- Directory names are never rewritten, because they are paths. `LoadAllInstalledAddons` skips a directory whose name is not valid UTF-8 or holds a control character, with a WARN.

### The catalogue validation table and real data

The field rules in the `strongbox/catalogue` delta were set from the full catalogue. A test reads a copy of the real full catalogue and requires zero entries discarded by the new rules.

### Input the review did not read

The first task reads `settings.go`, `protect.go`, `match.go`, `addons_dir.go`, and bw's `core.go`, `form.go` and `validators.go`. What it found, and what this change does about it, is recorded in `docs/security-review.md`:

- an addons directory added from the GUI was not checked to be absolute. It now must be;
- catalogue location names and labels had no rules. They now follow the catalogue's `name` and `label` rules;
- the addons directory's `file://` link was not escaped. It is now built with `net/url`.

### Discarded user catalogue entries

`Issue` gains a `Discarded` flag. `parse_catalogue` sets it on every issue that discards an entry, including an entry that is not an object and an entry for CurseForge or Tukui. `read_user_catalogue` logs those at WARN, and `write_user_catalogue` preserves the file before writing when its last reading discarded anything.

## Risks / Trade-offs

- [Existing users' nfo files fail the stricter reading and their addons become ignored] → The reason names the file and is logged at INFO. Strongbox 7 output was surveyed and fits the schemas. A test reads nfo fixtures for every strongbox 7 shape.
- [Catalogue rules discard real entries] → Checked against the full catalogue by a test.
- [GitLab paths deeper than three segments] → The grammar accepts two or three segments, the same as `ParseURL`'s cut and strongbox 7. A deeper project cannot be added. The full catalogue has no GitLab entries, and none in the v7 fixtures is deeper than three.

## Migration Plan

Nothing is rewritten on upgrade. Legacy nfo objects are migrated only when strongbox next writes that nfo file for another reason.
