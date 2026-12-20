## 1. Survey

- [x] 1.1 Read `strongbox/src/settings.go`, `protect.go`, `match.go`, `addons_dir.go` and `bw/core/core.go`, `form.go`, `validators.go`. List any input they accept that becomes a URL, path, source ID or displayed text, and note it in `docs/security-review.md`
- [x] 1.2 Copy the real full catalogue and a set of strongbox 7 nfo files (every shape and legacy host found) into `strongbox/src/testdata` as fixtures

## 2. Shared validators

- [x] 2.1 Write failing table tests for `valid_source_id`: valid and invalid IDs per source, including `..`, `.`, percent-encoded characters, empty segments, a leading hyphen, and over-long owners and repositories
- [x] 2.2 Implement `valid_source_id` in `strongbox/src/validate.go`
- [x] 2.3 Write failing table tests for `parse_input_url`: `http` converted on known hosts and refused on others, user information, ports, query and fragment removed, percent-encoded `/` and `?` in path segments, relative URLs
- [x] 2.4 Implement `parse_input_url` and `valid_text`
- [x] 2.5 Add fuzz tests: `parse_input_url` never returns a URL with a query, fragment, user information or port; `valid_source_id` accepts only IDs that, placed into the GitHub, GitLab or WoWInterface API URL, leave the URL's path prefix and query unchanged

## 3. Sources and URLs

- [x] 3.1 Write failing tests that `github_source_id_from_url`, GitLab's `ParseURL`, WoWInterface's `ParseURL` and `ParseAddonURL` refuse the payloads in the input-validation spec, and convert `http` on known hosts
- [x] 3.2 Rebuild them on `parse_input_url` and `valid_source_id`
- [x] 3.3 Make each host's `FindAddon` and `ExpandSummary` refuse an invalid source ID before any request, with tests
- [x] 3.4 Make catalogue location sources in settings go through `parse_input_url`, with a test that `http://raw.githubusercontent.com/...` becomes `https://`
- [x] 3.5 Check the catalogue entry built by GitHub's and GitLab's `FindAddon` from a host's response with the catalogue's field rules, with a test

## 4. Catalogues

- [x] 4.1 Write failing tests for each scenario in the catalogue delta, and a test that the real full catalogue fixture loses no entries
- [x] 4.2 Add the field rules to `parse_catalogue`
- [x] 4.3 Write failing tests for the user catalogue: an invalid entry is discarded with a WARN, others load, and the file is preserved as `.invalid` before the next write. Include a strongbox 7 user catalogue fixture
- [x] 4.4 Implement the user catalogue behaviour
- [x] 4.5 Add a fuzz test for `parse_catalogue`: every entry it returns passes the field rules

## 5. nfo files

- [x] 5.1 Write failing tests from the nfo delta:
  - unknown key
  - invalid source ID
  - legacy entries in a source map list
  - CurseForge addon
  - a legacy entry beneath a current one
  - migration on write
  - an edited nfo with an unknown source
  - the strongbox 7 nfo fixtures, all accepted
- [x] 5.2 Implement strict reading in `parse_nfo_file` with the write schemas, the legacy schema, the source ID grammar, the text rules and unknown-key detection
- [x] 5.3 Mark legacy objects in the `NFOFile` stack and write them as grouping-only objects in `marshal_nfo_file`
- [x] 5.4 Write failing tests for the implicit-ignore scenarios (legacy host, invalid nfo, legacy addon explicitly un-ignored), then add `NFOInvalid` and the two conditions, and log each ignored addon's reason at INFO when the addons dir loads
- [x] 5.5 Report the new reasons in `inspect.go`'s `ignored_reason`, with tests
- [x] 5.6 Add a fuzz test for `parse_nfo_file`: every file it accepts is written back by `marshal_nfo_file` without a validation error

## 6. .toc files and directory names

- [x] 6.1 Write a failing test that a `.toc` with a Latin-1 byte gives notes ending in U+FFFD, then convert `.toc` contents to valid UTF-8 when read
- [x] 6.2 Write a failing test that an addon directory whose name holds the byte `0xFF` is skipped with a WARN and left unchanged, then implement it
- [x] 6.3 Add a fuzz test for `parse_toc_file`: it never panics and every value it returns is valid UTF-8
- [x] 6.4 Refuse a relative addons directory added from the GUI, and escape the addons directory's `file://` link, from the survey in 1.1

## 7. Finish

- [x] 7.1 Run `./manage.sh test` with `DISPLAY` unset and the `revive` linter, and fix any failures
- [x] 7.2 Run the application against a copy of an addons dir holding CurseForge, Tukui and current nfo files and a hand-edited invalid nfo file. Confirm the legacy and invalid addons are ignored with their reasons logged, and the rest load and update as before. Done with `sbinspect addons`; updates are covered by the tests
- [x] 7.3 Add a CHANGELOG entry (noting stricter catalogue and nfo reading, and that legacy-host addons are now ignored) and commit
