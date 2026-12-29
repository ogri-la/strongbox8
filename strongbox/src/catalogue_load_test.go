package strongbox

// catalogue parsing, freshness, recovery and combining with the user catalogue.
// clj: `catalogue_test.clj`, `core_test.clj/re-download-catalogue-on-bad-data*`,
// `http-500-downloading-catalogue`, `add-user-addon!*`, `refresh-user-catalogue-item*`,
// `scheduled-user-catalogue-refresh`

import (
	"bw/core"
	"bw/http_utils"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// returns a catalogue file's contents holding `entries`, raw JSON objects.
func catalogue_json(entries ...string) string {
	return fmt.Sprintf(`{"spec": {"version": 2}, "datestamp": "2026-10-03", "total": %d, "addon-summary-list": [%s]}`,
		len(entries), strings.Join(entries, ","))
}

// returns the addon page URL of `source`/`source_id`, as the catalogue builder writes it.
func catalogue_entry_url(source string, source_id string) string {
	switch source {
	case SOURCE_GITHUB:
		return "https://github.com/" + source_id
	case SOURCE_GITLAB:
		return "https://gitlab.com/" + source_id
	case SOURCE_WOWI:
		return "https://www.wowinterface.com/downloads/info" + source_id
	}
	return "https://example.org/" + source_id
}

// returns a catalogue entry for `source`/`source_id` with the required fields only.
func catalogue_entry(source string, source_id string, label string) string {
	return fmt.Sprintf(`{"url": "%s", "name": "%s", "label": "%s", "updated-date": "2026-01-01T00:00:00Z",
		"source": "%s", "source-id": "%s", "game-track-list": ["retail"]}`, catalogue_entry_url(source, source_id), strings.ReplaceAll(strings.ToLower(label), " ", "-"), label, source, source_id)
}

// returns `entry`, a catalogue entry from `catalogue_entry`, with `key` set to `val`.
func catalogue_entry_with(t *testing.T, entry string, key string, val any) string {
	t.Helper()
	m := map[string]any{}
	assert.NoError(t, json.Unmarshal([]byte(entry), &m))
	m[key] = val
	b, err := json.Marshal(m)
	assert.NoError(t, err)
	return string(b)
}

func Test_parse_catalogue__fixtures(t *testing.T) {
	actual, issues, err := parse_catalogue(test_fixture_bytes("catalogues/catalogue.json"), CAT_SHORT)
	assert.NoError(t, err)
	assert.Empty(t, issues)
	assert.Len(t, actual.AddonSummaryList, 1)
	assert.Equal(t, "short", actual.Name)

	// a catalogue written by strongbox-catalogue-builder-go, with entries lacking tags and
	// downloads, and forever and mists game tracks
	b := test_fixture_bytes("catalogues/builder-short-catalogue.json")
	actual, issues, err = parse_catalogue(b, CAT_SHORT)
	assert.NoError(t, err)
	assert.Empty(t, issues)
	assert.Len(t, actual.AddonSummaryList, 42)
	game_tracks := map[GameTrackID]bool{}
	for _, ca := range actual.AddonSummaryList {
		assert.NotNil(t, ca.TagList)
		for _, gt := range ca.GameTrackIDList {
			game_tracks[gt] = true
		}
	}
	assert.True(t, game_tracks[GAMETRACK_FOREVER])
	assert.True(t, game_tracks[GAMETRACK_CLASSIC_MISTS])
}

// clj: `catalogue_test.clj/read-bad-catalogue`
func Test_parse_catalogue__invalid(t *testing.T) {
	cases := []string{
		``,
		`[]`,
		`{"spec": {"version": 1}, "datestamp": "2026-10-03", "total": 0, "addon-summary-list": []}`,
		`{"spec": {"version": 2}, "datestamp": "2026-10-03", "total": 5, "addon-summary-list": []}`,
		`{"spec": {"version": 2}, "datestamp": "not a date", "total": 0, "addon-summary-list": []}`,
		`{"spec": {"version": 2}, "datestamp": "2026-10-03", "addon-summary-list": []}`,
	}
	for _, given := range cases {
		_, _, err := parse_catalogue([]byte(given), CAT_SHORT)
		assert.Error(t, err, given)
	}
}

func Test_parse_catalogue__entries(t *testing.T) {
	long_description := strings.Repeat("é", 300)
	given := catalogue_json(
		catalogue_entry("github", "a/b", "Good"),
		`{"url": "x"}`, // missing fields
		`"not an object"`,
		catalogue_entry("curseforge", "1", "Dead"),
		catalogue_entry("tukui", "2", "AlsoDead"),
		catalogue_entry("github", "a/b", "Duplicate"),
		`{"url": "https://www.wowinterface.com/downloads/info3-C.html", "name": "c", "label": "C", "updated-date": "2026-01-01T00:00:00Z", "source": "wowinterface",
		  "source-id": 3, "game-track-list": ["retail", "classic-bfa", "forever"], "description": "`+long_description+`"}`,
	)
	actual, issues, err := parse_catalogue([]byte(given), CAT_SHORT)
	assert.NoError(t, err)
	assert.Len(t, actual.AddonSummaryList, 2)
	assert.Equal(t, 2, actual.Total)
	assert.Equal(t, "Good", actual.AddonSummaryList[0].Label)
	assert.Equal(t, []string{}, actual.AddonSummaryList[0].TagList)
	assert.Equal(t, 0, actual.AddonSummaryList[0].DownloadCount)

	c := actual.AddonSummaryList[1]
	assert.Equal(t, FlexString("3"), c.SourceID)
	assert.Equal(t, []GameTrackID{GAMETRACK_RETAIL, GAMETRACK_FOREVER}, c.GameTrackIDList)
	assert.Equal(t, CATALOGUE_DESCRIPTION_MAX, len([]rune(c.Description)))
	assert.NotEmpty(t, issues)
}

// entries are checked field by field. see the `strongbox/catalogue` spec.
func Test_parse_catalogue__field_rules(t *testing.T) {
	good := catalogue_entry("github", "owner/repo", "Good")
	cases := []struct {
		given    string
		expected bool
	}{
		{good, true},
		{catalogue_entry("gitlab", "group/sub/project", "Good"), true},
		{catalogue_entry("wowinterface", "123", "Good"), true},
		{catalogue_entry_with(t, good, "url", "https://github.com/Owner/Repo"), true},
		{catalogue_entry_with(t, good, "url", "https://github.com/owner/repo?tab=readme#top"), true},
		{catalogue_entry_with(t, good, "url", "http://github.com/owner/repo"), true},
		{catalogue_entry_with(t, good, "name", "-dash"), true},
		{catalogue_entry_with(t, good, "name", "$dollar"), true},
		{catalogue_entry_with(t, good, "description", "\t\t\t\tindented\r\nlines"), true},
		{catalogue_entry_with(t, good, "tag-list", []string{"ui", "bags"}), true},

		{catalogue_entry("github", "../../user", "Bad"), false},
		{catalogue_entry("example", "a/b", "Bad"), false},
		{catalogue_entry("wowinterface", "12&x=1", "Bad"), false},
		{catalogue_entry_with(t, good, "url", "https://github.com/other/repo"), false},
		{catalogue_entry_with(t, good, "url", "https://example.org/owner/repo"), false},
		{catalogue_entry_with(t, good, "url", "https://gitlab.com/owner/repo"), false},
		{catalogue_entry_with(t, good, "url", "http://example.org/owner/repo"), false},
		{catalogue_entry_with(t, good, "url", "https://github.com/owner/repo/"+strings.Repeat("x", 255)), false},
		{catalogue_entry_with(t, catalogue_entry("wowinterface", "123", "Bad"), "url", "https://example.org/downloads/info123"), false},
		{catalogue_entry_with(t, good, "name", "has space"), false},
		{catalogue_entry_with(t, good, "name", strings.Repeat("n", 129)), false},
		{catalogue_entry_with(t, good, "label", "bell\u0007"), false},
		{catalogue_entry_with(t, good, "label", strings.Repeat("l", 129)), false},
		{catalogue_entry_with(t, good, "description", "nul\u0000"), false},
		{catalogue_entry_with(t, good, "tag-list", []string{""}), false},
		{catalogue_entry_with(t, good, "tag-list", []string{strings.Repeat("t", 65)}), false},
		{catalogue_entry_with(t, good, "tag-list", slices.Repeat([]string{"t"}, 33)), false},
		{catalogue_entry_with(t, good, "tag-list", []string{"a\nb"}), false},
	}
	for _, c := range cases {
		actual, _, err := parse_catalogue([]byte(catalogue_json(c.given)), CAT_SHORT)
		assert.NoError(t, err)
		if c.expected {
			assert.Len(t, actual.AddonSummaryList, 1, c.given)
		} else {
			assert.Empty(t, actual.AddonSummaryList, c.given)
		}
	}
}

// the URL of an entry is read without its query or fragment.
func Test_parse_catalogue__url_normalised(t *testing.T) {
	given := catalogue_entry_with(t, catalogue_entry("github", "owner/repo", "Good"), "url", "http://github.com/owner/repo?x=1#y")
	actual, _, err := parse_catalogue([]byte(catalogue_json(given)), CAT_SHORT)
	assert.NoError(t, err)
	assert.Equal(t, "https://github.com/owner/repo", actual.AddonSummaryList[0].URL)
}

// two kept entries share a URL, and so a group ID, only when they name the same addon.
// an entry's URL must name its own source ID, so removing a query cannot make two
// addons share one.
func Test_parse_catalogue__shared_url_names_same_addon(t *testing.T) {
	given := catalogue_json(
		catalogue_entry_with(t, catalogue_entry("github", "owner/repo", "A"), "url", "https://github.com/owner/repo?x=1"),
		catalogue_entry_with(t, catalogue_entry("github", "owner/other", "B"), "url", "https://github.com/owner/repo?x=2"),
		catalogue_entry_with(t, catalogue_entry("github", "Owner/Repo", "C"), "url", "https://github.com/owner/repo#c"),
		catalogue_entry_with(t, catalogue_entry("wowinterface", "123", "D"), "url", "https://www.wowinterface.com/downloads/info123?x=1"),
		catalogue_entry_with(t, catalogue_entry("wowinterface", "124", "E"), "url", "https://www.wowinterface.com/downloads/info123?x=2"),
	)
	actual, _, err := parse_catalogue([]byte(given), CAT_SHORT)
	assert.NoError(t, err)

	by_url := map[string][]CatalogueAddon{}
	for _, ca := range actual.AddonSummaryList {
		by_url[ca.URL] = append(by_url[ca.URL], ca)
	}
	for url, ca_list := range by_url {
		for _, ca := range ca_list[1:] {
			assert.Equal(t, ca_list[0].Source, ca.Source, url)
			assert.True(t, strings.EqualFold(string(ca_list[0].SourceID), string(ca.SourceID)), url)
		}
	}
	expected := []string{"A", "D"}
	labels := []string{}
	for _, ca := range actual.AddonSummaryList {
		labels = append(labels, ca.Label)
	}
	assert.ElementsMatch(t, expected, labels, "entries whose URL names another addon, and duplicates in another case, are discarded")
}

func Test_source_key(t *testing.T) {
	cases := []struct {
		source    Source
		source_id string
		expected  string
	}{
		{SOURCE_GITHUB, "Owner/Repo", "github/owner/repo"},
		{SOURCE_GITLAB, "Group/Sub/Project", "gitlab/group/sub/project"},
		{SOURCE_WOWI, "123", "wowinterface/123"},
	}
	for _, c := range cases {
		actual := source_key(c.source, c.source_id)
		assert.Equal(t, c.expected, actual)
	}
}

// tabs and line breaks in a description are kept as they are.
func Test_parse_catalogue__description_whitespace_kept(t *testing.T) {
	expected := "\t\t\t\tindented\r\nlines"
	given := catalogue_entry_with(t, catalogue_entry("github", "owner/repo", "Good"), "description", expected)
	actual, _, err := parse_catalogue([]byte(catalogue_json(given)), CAT_SHORT)
	assert.NoError(t, err)
	assert.Equal(t, expected, actual.AddonSummaryList[0].Description)
}

// the full catalogue published by the catalogue builder loses no entries to the rules.
func Test_parse_catalogue__real_full_catalogue(t *testing.T) {
	f, err := os.Open(test_fixture_path("catalogues/full-catalogue.json.gz"))
	assert.NoError(t, err)
	defer f.Close()
	reader, err := gzip.NewReader(f)
	assert.NoError(t, err)
	given, err := io.ReadAll(reader)
	assert.NoError(t, err)

	raw := struct {
		Total int `json:"total"`
	}{}
	assert.NoError(t, json.Unmarshal(given, &raw))
	actual, issues, err := parse_catalogue(given, CAT_FULL)
	assert.NoError(t, err)
	assert.NotEmpty(t, actual.AddonSummaryList)
	// the builder publishes a few duplicate entries, discarded by an older rule
	for _, issue := range issues {
		assert.Contains(t, issue.Message, "discarding duplicate catalogue entry")
	}
	assert.Equal(t, raw.Total, len(actual.AddonSummaryList)+len(issues))
}

// every entry `parse_catalogue` returns meets the field rules.
func FuzzParseCatalogue(f *testing.F) {
	f.Add(catalogue_entry("github", "owner/repo", "Good"), "url", "https://github.com/owner/repo")
	f.Add(catalogue_entry("wowinterface", "123", "Good"), "label", "x")
	f.Add(catalogue_entry("gitlab", "a/b/c", "Good"), "source-id", "a/../b")
	f.Fuzz(func(t *testing.T, entry string, key string, val string) {
		m := map[string]any{}
		if json.Unmarshal([]byte(entry), &m) != nil {
			return
		}
		m[key] = val
		b, _ := json.Marshal(m)
		actual, _, err := parse_catalogue([]byte(catalogue_json(string(b))), CAT_SHORT)
		if err != nil {
			return
		}
		for _, ca := range actual.AddonSummaryList {
			assert.NoError(t, catalogue_entry_error(ca))
		}
	})
}

// an invalid entry in the user catalogue is discarded with a WARN, and the file is kept
// before it is next written.
func Test_read_user_catalogue__invalid_entry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user-catalogue.json")
	given := catalogue_json(catalogue_entry("github", "owner/repo", "Good"), catalogue_entry("github", "../x", "Bad"))
	assert.NoError(t, os.WriteFile(path, []byte(given), 0o600))

	var actual Catalogue
	log := capture_log(func() { actual = read_user_catalogue(path) })
	assert.Len(t, actual.AddonSummaryList, 1)
	assert.Equal(t, "Good", actual.AddonSummaryList[0].Label)
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, "../x")

	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	assert.NoError(t, write_user_catalogue(path, actual, now))
	preserved, err := os.ReadFile(invalid_copy_path(path, now))
	assert.NoError(t, err)
	assert.Equal(t, given, string(preserved))
}

// a strongbox 7 user catalogue is read with the same rules. entries for hosts that no
// longer exist are dropped, every other entry is kept.
func Test_read_user_catalogue__v7(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user-catalogue.json")
	assert.NoError(t, os.WriteFile(path, test_fixture_bytes("v7/user-catalogue--populated.json"), 0o600))
	actual := read_user_catalogue(path)
	keys := []string{}
	for _, ca := range actual.AddonSummaryList {
		keys = append(keys, ca.Key())
	}
	expected := []string{"github/stanzilla/advancedinterfaceoptions", "gitlab/thing-engineering/wowthing/wowthing-collector", "wowinterface/24566"}
	assert.Equal(t, expected, keys)
	assert.Equal(t, "Stanzilla/AdvancedInterfaceOptions", string(actual.AddonSummaryList[0].SourceID), "the source ID keeps its case")

	// the dropped entries are kept in a copy before the file is next written
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	assert.NoError(t, write_user_catalogue(path, actual, now))
	preserved, err := os.ReadFile(invalid_copy_path(path, now))
	assert.NoError(t, err)
	assert.Equal(t, test_fixture_bytes("v7/user-catalogue--populated.json"), preserved)
}

// every entry that is not kept is reported as discarded, so a user catalogue holding it is
// copied before it is next written.
func Test_parse_catalogue__every_dropped_entry_discarded(t *testing.T) {
	for _, given := range []string{`"not an object"`, `[]`, catalogue_entry("curseforge", "123", "Gone"), catalogue_entry("tukui", "-1", "Gone")} {
		_, issue_list, err := parse_catalogue([]byte(catalogue_json(given)), CatalogueLocation{})
		assert.NoError(t, err, given)
		assert.True(t, discarded(issue_list), given)
	}
}

// an entry in both catalogues comes from the selected catalogue whole.
func Test_combine_catalogues(t *testing.T) {
	selected := Catalogue{AddonSummaryList: []CatalogueAddon{
		{Source: "github", SourceID: "a/b", Label: "AB"},
		{Source: "wowinterface", SourceID: "1", Label: "One"},
	}}
	user := Catalogue{AddonSummaryList: []CatalogueAddon{
		{Source: "github", SourceID: "a/b", Label: "AB (user)", Description: "user description"},
		{Source: "gitlab", SourceID: "g/h", Label: "GH"},
	}}
	actual := combine_catalogues(selected, user)
	assert.Equal(t, 3, actual.Total)
	assert.Equal(t, []string{"AB", "One", "GH"}, []string{actual.AddonSummaryList[0].Label, actual.AddonSummaryList[1].Label, actual.AddonSummaryList[2].Label})
	assert.Equal(t, "", actual.AddonSummaryList[0].Description, "no field comes from the user catalogue")
	assert.True(t, actual.AddonSummaryList[0].Starred())
	assert.False(t, actual.AddonSummaryList[1].Starred())
	assert.True(t, actual.AddonSummaryList[2].Starred())
}

// an entry in the user catalogue stars the catalogue's entry for the same addon in another case.
func Test_combine_catalogues__source_id_case(t *testing.T) {
	selected := Catalogue{AddonSummaryList: []CatalogueAddon{{Source: "github", SourceID: "owner/repo", Label: "AB"}}}
	user := Catalogue{AddonSummaryList: []CatalogueAddon{{Source: "github", SourceID: "Owner/Repo", Label: "AB (user)"}}}
	actual := combine_catalogues(selected, user)
	assert.Equal(t, 1, actual.Total)
	assert.True(t, actual.AddonSummaryList[0].Starred())
}

// --- downloading and loading

// returns an app with default settings whose HTTP requests are answered by `routes`.
func test_app_with_routes(t *testing.T, routes map[string]http_utils.Fixture) (*core.App, *http_utils.FixtureTransport) {
	t.Helper()
	app := test_app_with_settings(t, NewSettings())
	ft := http_utils.NewFixtureTransport(routes)
	app.HTTPClient.Transport = ft
	return app, ft
}

func Test_LoadCatalogue(t *testing.T) {
	app, ft := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: test_fixture_bytes("catalogues/builder-short-catalogue.json")},
	})
	assert.NoError(t, LoadCatalogue(app))
	cat, ok := loaded_catalogue(app)
	assert.True(t, ok)
	assert.Len(t, cat.AddonSummaryList, 42)
	assert.Len(t, app.FilterResultListByNS(NS_CATALOGUE_ADDON), 42)
	assert.Equal(t, []string{CAT_SHORT.Source}, ft.Requested())

	// loading again replaces rather than adds
	assert.NoError(t, LoadCatalogue(app))
	assert.Len(t, app.FilterResultListByNS(NS_CATALOGUE_ADDON), 42)
}

func Test_LoadCatalogue__fresh_copy_reused(t *testing.T) {
	app, ft := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "AB")))},
	})
	assert.NoError(t, LoadCatalogue(app))
	assert.NoError(t, LoadCatalogue(app))
	assert.Len(t, ft.Requested(), 1)

	// a stale copy is downloaded again
	path := CataloguePath(app, "short")
	two_hours_ago := time.Now().Add(-2 * time.Hour)
	os.Chtimes(path, two_hours_ago, two_hours_ago)
	assert.NoError(t, LoadCatalogue(app))
	assert.Len(t, ft.Requested(), 2)
}

// clj: `core_test.clj/http-500-downloading-catalogue`
func Test_LoadCatalogue__server_error_keeps_old_copy(t *testing.T) {
	app, ft := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "AB")))},
	})
	assert.NoError(t, LoadCatalogue(app))
	path := CataloguePath(app, "short")
	before, _ := os.ReadFile(path)
	two_hours_ago := time.Now().Add(-2 * time.Hour)
	os.Chtimes(path, two_hours_ago, two_hours_ago)

	ft.Set(CAT_SHORT.Source, http_utils.Fixture{Status: 500, Body: []byte("oops")})
	assert.NoError(t, LoadCatalogue(app), "the old copy is still used")
	after, _ := os.ReadFile(path)
	assert.Equal(t, before, after)
}

func Test_LoadCatalogue__server_error_no_copy(t *testing.T) {
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Status: 500},
	})
	assert.Error(t, LoadCatalogue(app))
	assert.NoFileExists(t, CataloguePath(app, "short"))
	cat, ok := loaded_catalogue(app)
	assert.True(t, ok, "an empty catalogue is loaded so the user catalogue still works")
	assert.Empty(t, cat.AddonSummaryList)
}

// clj: `core_test.clj/re-download-catalogue-on-bad-data`
func Test_LoadCatalogue__corrupt_copy_downloaded_again(t *testing.T) {
	app, ft := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "AB")))},
	})
	path := CataloguePath(app, "short")
	core.MakeParents(path)
	os.WriteFile(path, []byte(""), 0o644) // fresh, but empty

	assert.NoError(t, LoadCatalogue(app))
	cat, _ := loaded_catalogue(app)
	assert.Len(t, cat.AddonSummaryList, 1)
	assert.Len(t, ft.Requested(), 1)
}

// clj: `core_test.clj/re-download-catalogue-on-bad-data-2`
func Test_LoadCatalogue__corrupt_twice(t *testing.T) {
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte("{not json")},
	})
	assert.Error(t, LoadCatalogue(app))
	cat, _ := loaded_catalogue(app)
	assert.Empty(t, cat.AddonSummaryList)
}

func Test_SwitchCatalogue(t *testing.T) {
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source:  {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "Short")))},
		CAT_GITHUB.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "c/d", "Github1"), catalogue_entry("github", "e/f", "Github2")))},
	})
	assert.NoError(t, LoadCatalogue(app))
	assert.NoError(t, SwitchCatalogue(app, "github"))
	cat, _ := loaded_catalogue(app)
	assert.Len(t, cat.AddonSummaryList, 2)
	assert.Len(t, app.FilterResultListByNS(NS_CATALOGUE_ADDON), 2, "search results are replaced")
	assert.Equal(t, "github", saved_settings(t, app).Preferences.SelectedCatalogue)

	assert.Error(t, SwitchCatalogue(app, "nope"))
}

// --- user catalogue

// clj: `core_test.clj/add-user-addon!`, `--idempotence`, `remove-user-addon!`
func Test_user_catalogue_star_unstar(t *testing.T) {
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "AB")))},
	})
	assert.NoError(t, LoadCatalogue(app))
	path := get_paths(app)["strongbox.paths.user-catalogue-file"]
	assert.NoFileExists(t, path, "no user catalogue until an addon is added")

	ca := CatalogueAddon{URL: "https://gitlab.com/g/h", Name: "gh", Label: "GH", Source: "gitlab", SourceID: "g/h",
		UpdatedDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), GameTrackIDList: []GameTrackID{"retail"}, TagList: []string{}}
	for range 3 {
		assert.NoError(t, StarCatalogueAddon(app, ca))
	}
	user := read_user_catalogue(path)
	assert.Len(t, user.AddonSummaryList, 1)
	cat, _ := loaded_catalogue(app)
	assert.Len(t, cat.AddonSummaryList, 2, "the starred addon can be found")
	assert.True(t, cat.AddonSummaryList[1].Starred())

	assert.NoError(t, UnstarCatalogueAddon(app, ca))
	assert.NoError(t, UnstarCatalogueAddon(app, ca), "removing an absent addon is harmless")
	assert.Empty(t, read_user_catalogue(path).AddonSummaryList)
	cat, _ = loaded_catalogue(app)
	assert.Len(t, cat.AddonSummaryList, 1)
}

// starring shows at once on installed addons matched to the addon, whose match is kept.
func Test_star_installed(t *testing.T) {
	ab := CatalogueAddon{Source: "github", SourceID: "a/b", Name: "everyaddon", Label: "EveryAddon", URL: "https://github.com/a/b",
		UpdatedDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), GameTrackIDList: []GameTrackID{"retail"}, TagList: []string{}}
	cd := ab
	cd.SourceID, cd.URL = "c/d", "https://github.com/c/d"
	for label, entry := range map[string]string{
		"in the catalogue":           catalogue_entry("github", "a/b", "EveryAddon"),
		"only in the user catalogue": catalogue_entry("github", "x/y", "Other"),
	} {
		app, _, _ := app_with_installed(t, map[string]http_utils.Fixture{CAT_SHORT.Source: {Body: []byte(catalogue_json(entry))}},
			test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.0"})
		star := func() string {
			_, a := only_addon(t, app)
			return a.ItemMap()["starred"]
		}
		assert.NoError(t, LoadCatalogue(app), label)
		assert.NoError(t, StarCatalogueAddon(app, ab), label)
		assert.NoError(t, Reconcile(app), label)
		assert.Equal(t, "★", star(), label)

		assert.NoError(t, UnstarCatalogueAddon(app, ab), label)
		assert.Equal(t, "☆", star(), label)
		assert.NoError(t, StarCatalogueAddon(app, cd), label)
		assert.Equal(t, "☆", star(), "another addon was starred")
		_, a := only_addon(t, app)
		assert.Equal(t, ab.Key(), a.CatalogueAddon.Key(), label)
	}
}

func Test_write_user_catalogue__preserves_unreadable(t *testing.T) {
	path := t.TempDir() + "/user-catalogue.json"
	os.WriteFile(path, []byte("{broken"), 0o644)
	assert.Empty(t, read_user_catalogue(path).AddonSummaryList)

	now := time.Date(2026, 10, 5, 1, 2, 3, 0, time.UTC)
	assert.NoError(t, write_user_catalogue(path, Catalogue{}, now))
	preserved, err := os.ReadFile(invalid_copy_path(path, now))
	assert.NoError(t, err)
	assert.Equal(t, "{broken", string(preserved))
	written := read_user_catalogue(path)
	assert.Equal(t, "2026-10-05", written.Datestamp)
}

// clj: `core_test.clj/refresh-user-catalogue-item*`
func Test_refresh_user_catalogue(t *testing.T) {
	user := Catalogue{AddonSummaryList: []CatalogueAddon{
		{Source: "github", SourceID: "a/b", Label: "AB", DownloadCount: 10},
		{Source: "gitlab", SourceID: "g/h", Label: "GH"},
		{Source: "github", SourceID: "x/y", Label: "XY"},
	}}
	full := Catalogue{AddonSummaryList: []CatalogueAddon{{Source: "github", SourceID: "a/b", Label: "AB", DownloadCount: 20}}}
	find_addon := func(ca CatalogueAddon) (CatalogueAddon, error) {
		if ca.SourceID == "x/y" {
			return CatalogueAddon{}, errors.New("host unreachable")
		}
		ca.DownloadCount = 5
		return ca, nil
	}
	actual := refresh_user_catalogue(user, full, find_addon)
	assert.Equal(t, 20, actual.AddonSummaryList[0].DownloadCount, "from the full catalogue")
	assert.Equal(t, 5, actual.AddonSummaryList[1].DownloadCount, "found at its host")
	assert.Equal(t, "XY", actual.AddonSummaryList[2].Label, "kept when it cannot be found")
	assert.Equal(t, 3, actual.Total)
}

// a refresh replaces only the entries it refreshed: an addon starred or unstarred while
// the refresh ran keeps that change.
func Test_user_catalogue_apply_refresh(t *testing.T) {
	ab := CatalogueAddon{Source: "github", SourceID: "a/b", Label: "AB"}
	gh := CatalogueAddon{Source: "gitlab", SourceID: "g/h", Label: "GH"}
	xy := CatalogueAddon{Source: "github", SourceID: "x/y", Label: "XY"}
	given_before := Catalogue{AddonSummaryList: []CatalogueAddon{ab, gh}}
	ab_new := ab
	ab_new.Label = "AB new"
	gh_new := gh
	gh_new.Label = "GH new"
	given_refreshed := Catalogue{AddonSummaryList: []CatalogueAddon{ab_new, gh_new}}
	given_current := Catalogue{AddonSummaryList: []CatalogueAddon{ab, xy}} // 'gh' unstarred, 'xy' starred

	expected := []CatalogueAddon{ab_new, xy}
	actual := user_catalogue_apply_refresh(given_current, given_before, given_refreshed)
	assert.Equal(t, expected, actual.AddonSummaryList)
	assert.Equal(t, 2, actual.Total)
}

// clj: `core_test.clj/scheduled-user-catalogue-refresh`
func Test_user_catalogue_refresh_due(t *testing.T) {
	now := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	old := Catalogue{Datestamp: "2026-08-26", AddonSummaryList: []CatalogueAddon{{Label: "x"}}}
	recent := Catalogue{Datestamp: "2026-10-01", AddonSummaryList: []CatalogueAddon{{Label: "x"}}}
	assert.True(t, user_catalogue_refresh_due(old, true, now))
	assert.False(t, user_catalogue_refresh_due(old, false, now), "preference off")
	assert.False(t, user_catalogue_refresh_due(recent, true, now))
	assert.False(t, user_catalogue_refresh_due(Catalogue{Datestamp: "2020-01-01"}, true, now), "empty")

	// more than 28 days old, not exactly 28
	exactly := Catalogue{Datestamp: "2026-09-07", AddonSummaryList: []CatalogueAddon{{Label: "x"}}}
	assert.False(t, user_catalogue_refresh_due(exactly, true, now))
	assert.True(t, user_catalogue_refresh_due(exactly, true, now.Add(time.Hour)))
}

func Test_RefreshUserCatalogue(t *testing.T) {
	full := catalogue_json(catalogue_entry("github", "a/b", "AB"))
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_FULL.Source:                     {Body: []byte(full)},
		github_release_list_url("x/y"):      {Status: 404},
		github_release_list_url("aviana/c"): fixture("v7/github-repo-releases--aviana-healcomm.json"),
	})
	path := get_paths(app)["strongbox.paths.user-catalogue-file"]
	user := Catalogue{AddonSummaryList: []CatalogueAddon{
		{Source: "github", SourceID: "a/b", Label: "AB old", URL: "https://github.com/a/b", Name: "ab", GameTrackIDList: []GameTrackID{"retail"}, TagList: []string{}},
		{Source: "github", SourceID: "x/y", Label: "XY", URL: "https://github.com/x/y", Name: "xy", GameTrackIDList: []GameTrackID{"retail"}, TagList: []string{}},
		{Source: "github", SourceID: "aviana/c", Label: "C", URL: "https://github.com/aviana/c", Name: "c", GameTrackIDList: []GameTrackID{"retail"}, TagList: []string{}},
	}}
	assert.NoError(t, write_user_catalogue(path, user, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)))

	assert.NoError(t, RefreshUserCatalogue(app))
	actual := read_user_catalogue(path)
	assert.Equal(t, time.Now().UTC().Format("2006-01-02"), actual.Datestamp)
	labels := []string{}
	for _, ca := range actual.AddonSummaryList {
		labels = append(labels, ca.Label)
	}
	assert.Equal(t, []string{"AB", "XY", "HealComm"}, labels)
}

// the default catalogue locations, in order, with short selected.
func Test_default_catalogue_locations(t *testing.T) {
	settings := NewSettings()
	actual := []string{}
	for _, cl := range settings.CatalogueLocationList {
		actual = append(actual, cl.Name+"="+cl.Label)
	}
	expected := []string{"short=Short (default)", "full=Full", "wowinterface=WoWInterface", "github=GitHub"}
	assert.Equal(t, expected, actual)
	assert.Equal(t, "short", settings.Preferences.SelectedCatalogue)
}

// a server error keeps the previous copy in use, and is reported at WARN.
func Test_LoadCatalogue__server_error_uses_old_copy(t *testing.T) {
	app, ft := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "AB")))},
	})
	assert.NoError(t, LoadCatalogue(app))
	path := CataloguePath(app, "short")
	two_hours_ago := time.Now().Add(-2 * time.Hour)
	os.Chtimes(path, two_hours_ago, two_hours_ago)
	ft.Set(CAT_SHORT.Source, http_utils.Fixture{Status: 500})

	log := capture_log(func() { assert.NoError(t, LoadCatalogue(app)) })
	assert.Contains(t, log, "level=WARN")
	cat, ok := loaded_catalogue(app)
	assert.True(t, ok)
	assert.Equal(t, "AB", cat.AddonSummaryList[0].Label, "the old copy is loaded")
}

// with no catalogue, installed addons are still shown, unmatched.
func Test_LoadCatalogue__server_error_no_copy_addons_shown(t *testing.T) {
	app, _, _ := app_with_installed(t, map[string]http_utils.Fixture{CAT_SHORT.Source: {Status: 500}},
		test_addon_spec{DirList: []string{"EveryAddon"}})
	assert.Error(t, LoadCatalogue(app))
	Reconcile(app)
	results := addon_results(app)
	assert.Len(t, results, 1)
	assert.Nil(t, results[0].Item.(Addon).CatalogueAddon)
}

// an addon only in the user catalogue is searchable and matched to installed addons.
func Test_user_catalogue_addon_matched(t *testing.T) {
	app, _, _ := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b"})
	catalogue_to_state(app, Catalogue{}, Catalogue{AddonSummaryList: []CatalogueAddon{everyaddon_ca}})
	assert.NoError(t, Reconcile(app))
	a := addon_results(app)[0].Item.(Addon)
	if assert.NotNil(t, a.CatalogueAddon) {
		assert.Equal(t, everyaddon_ca.Key(), a.CatalogueAddon.Key())
	}
	r := app.GetResult("catalogue-addon:" + everyaddon_ca.Key())
	if assert.NotNil(t, r, "searchable") {
		assert.True(t, CatalogueSearchFilter("every", r.Item.(CatalogueAddon).ItemMap()))
	}
}

// switching catalogue lists the new catalogue's addons plus the user catalogue's.
func Test_SwitchCatalogue__user_catalogue_kept(t *testing.T) {
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source:  {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "Short")))},
		CAT_GITHUB.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "c/d", "Github1")))},
	})
	assert.NoError(t, StarCatalogueAddon(app, CatalogueAddon{URL: "https://github.com/u/v", Name: "mine", Label: "Mine", Source: SOURCE_GITHUB, SourceID: "u/v",
		GameTrackIDList: []GameTrackID{GAMETRACK_RETAIL}, UpdatedDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}))
	assert.NoError(t, LoadCatalogue(app))
	assert.NoError(t, SwitchCatalogue(app, "github"))

	actual := []string{}
	for _, r := range app.FilterResultListByNS(NS_CATALOGUE_ADDON) {
		actual = append(actual, r.Item.(CatalogueAddon).Label)
	}
	assert.ElementsMatch(t, []string{"Github1", "Mine"}, actual)
}

// an empty catalogue list downloads nothing.
func Test_LoadCatalogue__empty_catalogue_list(t *testing.T) {
	app, ft := test_app_with_routes(t, nil)
	apply_settings(app, func(s Settings) Settings {
		s.CatalogueLocationList = []CatalogueLocation{}
		s.Preferences.SelectedCatalogue = ""
		return s
	})
	LoadCatalogue(app)
	assert.Empty(t, ft.Requested())
}

// a search over no catalogue lists nothing and is not an error.
func Test_CatalogueSearchFilter__empty_catalogue(t *testing.T) {
	app, _ := test_app_with_routes(t, nil)
	assert.Empty(t, app.FilterResultListByNS(NS_CATALOGUE_ADDON))
	assert.False(t, CatalogueSearchFilter("anything", map[string]string{}))
}

// the catalogue addons matched to an addon in the selected addons dir are marked
// installed, and unmarked once it is uninstalled.
func Test_catalogue_addons_marked_installed(t *testing.T) {
	other := CatalogueAddon{URL: "https://github.com/c/d", Name: "other", Label: "Other", Source: SOURCE_GITHUB, SourceID: "c/d"}
	app, _, _ := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b"})
	catalogue_to_state(app, Catalogue{AddonSummaryList: []CatalogueAddon{everyaddon_ca, other}}, Catalogue{})
	assert.NoError(t, Reconcile(app))

	installed := func(ca CatalogueAddon) bool {
		return app.GetResult("catalogue-addon:" + ca.Key()).Item.(CatalogueAddon).Installed()
	}
	assert.True(t, installed(everyaddon_ca))
	assert.False(t, installed(other))
	assert.Equal(t, "installed", app.GetResult("catalogue-addon:" + everyaddon_ca.Key()).Item.(CatalogueAddon).ItemMap()["install"])

	r, _ := only_addon(t, app)
	assert.NoError(t, RemoveAddon(app, r))
	assert.False(t, installed(everyaddon_ca))
}

// starring an addon rebuilds the catalogue in state, which keeps what is known of the others.
func Test_StarCatalogueAddon__keeps_installed(t *testing.T) {
	app, _, _ := app_with_installed(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "EveryAddon"), catalogue_entry("github", "x/y", "Other")))},
	}, test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.0"})
	assert.NoError(t, LoadCatalogue(app))
	assert.NoError(t, Reconcile(app))
	installed := func() map[string]bool {
		out := map[string]bool{}
		for _, r := range app.FilterResultListByNS(NS_CATALOGUE_ADDON) {
			out[r.Item.(CatalogueAddon).Label] = r.Item.(CatalogueAddon).Installed()
		}
		return out
	}
	expected := map[string]bool{"EveryAddon": true, "Other": false}
	assert.Equal(t, expected, installed())
	cat, _ := loaded_catalogue(app)
	assert.NoError(t, StarCatalogueAddon(app, cat.AddonSummaryList[1]))
	assert.Equal(t, expected, installed())
}

// the install column follows whether there is an addons dir to install into and what is in it.
func Test_CatalogueAddon__install(t *testing.T) {
	app, path, _ := app_with_installed(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "EveryAddon"), catalogue_entry("github", "x/y", "Other")))},
	}, test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.0"})
	service := find_provider_service(t, SERVICE_ID_INSTALL_CAT_ADDON)
	rows := func() (texts []string, muted []bool, applies int) {
		result_list := app.FilterResultListByNS(NS_CATALOGUE_ADDON)
		for _, r := range result_list {
			texts = append(texts, r.Item.(CatalogueAddon).ItemMap()["install"])
			muted = append(muted, r.Tags.Contains(core.TAG_MUTED))
		}
		return texts, muted, len(service.SelectionOf(app, result_list))
	}
	assert.NoError(t, LoadCatalogue(app))
	assert.NoError(t, Reconcile(app))
	texts, muted, applies := rows()
	assert.Equal(t, []string{"installed", "install"}, texts)
	assert.Equal(t, []bool{true, false}, muted)
	assert.Equal(t, 1, applies)

	RemoveAddonsDir(app, path)
	texts, muted, applies = rows()
	assert.Equal(t, []string{"", ""}, texts)
	assert.Equal(t, []bool{false, false}, muted)
	assert.Equal(t, 0, applies)

	assert.NoError(t, AddAddonsDir(app, test_dir(t, "Empty")))
	texts, _, _ = rows()
	assert.Equal(t, []string{"install", "install"}, texts)
}
