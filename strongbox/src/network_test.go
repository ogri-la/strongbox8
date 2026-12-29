package strongbox

// the hosts strongbox talks to, and the checks on URLs taken from host responses.

import (
	"bw/core"
	"bw/http_utils"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

type recorded_chain struct {
	Source  string   `json:"source"`
	Purpose string   `json:"purpose"`
	HopList []string `json:"hop-list"`
}

// returns the redirect chains recorded from the real hosts.
func recorded_chains(t *testing.T) []recorded_chain {
	t.Helper()
	var given struct {
		ChainList []recorded_chain `json:"chain-list"`
	}
	assert.NoError(t, json.Unmarshal(test_fixture_bytes("redirect-chains.json"), &given))
	assert.NotEmpty(t, given.ChainList)
	return given.ChainList
}

func url_host(t *testing.T, raw_url string) string {
	t.Helper()
	u, err := url.Parse(raw_url)
	assert.NoError(t, err)
	return u.Hostname()
}

// returns an app allowing strongbox's hosts, whose real requests are answered by `routes`,
// through the app's cache, redirect handling and egress policy.
func egress_app(t *testing.T, routes map[string]http_utils.Fixture) (*core.App, *http_utils.FixtureTransport) {
	t.Helper()
	app := core.NewApp()
	app.AllowHosts(AllowedHosts()...)
	ft := http_utils.NewFixtureTransport(routes)
	app.SetNetwork(ft)
	return app, ft
}

// every host in a recorded chain is one of its source's hosts, and allowed.
func Test_hosts__cover_recorded_chains(t *testing.T) {
	hosts_for := map[string][]string{
		"catalogue":  CATALOGUE_HOSTS,
		"selfupdate": {GITHUB_API_HOST},
	}
	for source, host := range SOURCE_MAP {
		hosts_for[string(source)] = host.Hosts()
	}
	for _, chain := range recorded_chains(t) {
		expected, present := hosts_for[chain.Source]
		assert.True(t, present, chain.Source)
		for _, hop := range chain.HopList {
			actual := url_host(t, hop)
			assert.Contains(t, expected, actual, "%s %s", chain.Source, chain.Purpose)
			assert.Contains(t, AllowedHosts(), actual)
		}
	}
}

// each recorded chain is followed to its end through the app's transport.
func Test_hosts__recorded_chains_followed(t *testing.T) {
	for _, chain := range recorded_chains(t) {
		routes := map[string]http_utils.Fixture{}
		for i, hop := range chain.HopList {
			if i+1 < len(chain.HopList) {
				routes[hop] = http_utils.Fixture{Status: http.StatusFound, Header: http.Header{"Location": {chain.HopList[i+1]}}}
			} else {
				routes[hop] = http_utils.Fixture{Body: []byte("ok")}
			}
		}
		app, ft := egress_app(t, routes)
		output_path := filepath.Join(t.TempDir(), "download")
		assert.NoError(t, app.DownloadFile(chain.HopList[0], output_path, MAX_ZIP_BYTES, nil), "%s %s", chain.Source, chain.Purpose)
		assert.Equal(t, chain.HopList, ft.Requested())
	}
}

func Test_hosts__not_derived_from_data(t *testing.T) {
	assert.NotContains(t, AllowedHosts(), "example.org")
	assert.NotContains(t, AllowedHosts(), "www.curseforge.com")

	// a catalogue naming another host, even one that skipped the catalogue's checks, does
	// not make it allowed
	app := test_app_with_settings(t, NewSettings())
	app.AllowHosts(AllowedHosts()...)
	ft := http_utils.NewFixtureTransport(nil)
	app.SetNetwork(ft)
	ca := everyaddon_ca
	ca.URL = "https://example.org/a/b"
	catalogue_to_state(app, Catalogue{AddonSummaryList: []CatalogueAddon{ca}}, Catalogue{})
	_, err := app.Download("https://example.org/a/b", nil, MAX_API_BYTES)
	assert.ErrorIs(t, err, http_utils.ErrEgressRefused)
	assert.Empty(t, ft.Requested())
}

func Test_download_url_allowed(t *testing.T) {
	cases := []struct {
		source   Source
		given    string
		expected bool
	}{
		{SOURCE_GITHUB, "https://github.com/a/b/releases/download/v1/a.zip", true},
		{SOURCE_GITHUB, "https://GitHub.com/a/b/releases/download/v1/a.zip", true},
		{SOURCE_GITHUB, "http://github.com/a/b/releases/download/v1/a.zip", false},
		{SOURCE_GITHUB, "https://gitlab.com/a/b/-/releases/v1/downloads/a.zip", false},
		{SOURCE_GITHUB, "https://example.org/a.zip", false},
		{SOURCE_GITHUB, "https://github.com:8443/a.zip", false},
		{SOURCE_GITHUB, "", false},
		{SOURCE_GITLAB, "https://gitlab.com/a/b/-/releases/v1/downloads/a.zip", true},
		{SOURCE_GITLAB, "https://github.com/a/b/releases/download/v1/a.zip", false},
		{SOURCE_GITLAB, "https://192.168.1.1/a.zip", false},
		{SOURCE_WOWI, "https://cdn.wowinterface.com/downloads/getfile.php?id=1", true},
		{Source("gitplex"), "https://github.com/a.zip", false},
	}
	for _, c := range cases {
		err := download_url_allowed(c.source, c.given)
		if c.expected {
			assert.NoError(t, err, "%s %s", c.source, c.given)
		} else {
			assert.Error(t, err, "%s %s", c.source, c.given)
		}
	}
}

// --- updates

// a release asset whose download URL is on another host is not an update.
func Test_GithubAPI_ExpandSummary__download_on_another_host(t *testing.T) {
	given := `[{"name": "1.2.4", "tag_name": "1.2.4", "published_at": "2026-01-01T00:00:00Z", "assets": [
		{"name": "EveryAddon-1.2.4-retail.zip", "state": "uploaded", "content_type": "application/zip",
		 "browser_download_url": "https://example.org/EveryAddon-1.2.4-retail.zip"},
		{"name": "EveryAddon-1.2.4-classic.zip", "state": "uploaded", "content_type": "application/zip",
		 "browser_download_url": "https://github.com/a/b/releases/download/1.2.4/EveryAddon-1.2.4-classic.zip"}]}]`
	app, _ := host_app(t, map[string]http_utils.Fixture{github_release_list_url("a/b"): {Body: []byte(given)}})

	var actual []SourceUpdate
	var err error
	log := capture_log(func() { actual, err = (&GithubAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "a/b"}) })
	assert.NoError(t, err)
	assert.Len(t, actual, 1)
	assert.Equal(t, "https://github.com/a/b/releases/download/1.2.4/EveryAddon-1.2.4-classic.zip", actual[0].DownloadURL)
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, "a/b")
	assert.Contains(t, log, "example.org")
}

// returns a GitLab release list for woblight/nitro with the given asset links.
func gitlab_release_list(t *testing.T, link_list ...map[string]any) http_utils.Fixture {
	t.Helper()
	return json_fixture(t, []map[string]any{{
		"name": "v1.0", "tag_name": "v1.0", "released_at": "2026-01-01T00:00:00Z",
		"assets": map[string]any{"links": link_list},
	}})
}

const gitlab_nitro_releases = "https://gitlab.com/api/v4/projects/woblight%2Fnitro/releases"

func Test_GitlabAPI_ExpandSummary__link_on_another_host(t *testing.T) {
	app, _ := host_app(t, map[string]http_utils.Fixture{
		gitlab_nitro_releases: gitlab_release_list(t,
			map[string]any{"name": "Nitro-retail.zip", "url": "https://example.org/Nitro-retail.zip", "link_type": "package", "external": false},
			map[string]any{"name": "Nitro-classic.zip", "url": "https://gitlab.com/woblight/nitro/-/releases/v1.0/downloads/Nitro-classic.zip", "link_type": "package"},
		),
	})
	var actual []SourceUpdate
	log := capture_log(func() { actual, _ = (&GitlabAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "woblight/nitro"}) })
	assert.Len(t, actual, 1)
	assert.Equal(t, "Nitro-classic.zip", actual[0].AssetName)
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, "woblight/nitro")
	assert.Contains(t, log, "example.org")
}

func Test_GitlabAPI_ExpandSummary__release_json_rules(t *testing.T) {
	release_json := "https://gitlab.com/woblight/nitro/-/releases/v1.0/downloads/release.json"
	cases := []struct {
		link     map[string]any
		expected []string
	}{
		{map[string]any{"name": "release.json", "url": release_json, "link_type": "other"}, []string{gitlab_nitro_releases, release_json}},
		{map[string]any{"name": "release.json", "url": release_json, "link_type": "other", "external": true}, []string{gitlab_nitro_releases}},
		{map[string]any{"name": "release.json", "url": "https://example.org/release.json", "link_type": "other"}, []string{gitlab_nitro_releases}},
		{map[string]any{"name": "release.json", "url": "http://gitlab.com/woblight/nitro/release.json", "link_type": "other"}, []string{gitlab_nitro_releases}},
	}
	for _, c := range cases {
		app, ft := host_app(t, map[string]http_utils.Fixture{
			gitlab_nitro_releases: gitlab_release_list(t, c.link,
				map[string]any{"name": "Nitro.zip", "url": "https://gitlab.com/woblight/nitro/-/releases/v1.0/downloads/Nitro.zip", "link_type": "package"}),
			release_json: json_fixture(t, map[string]any{"releases": []any{}}),
		})
		(&GitlabAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "woblight/nitro"})
		assert.Equal(t, c.expected, ft.Requested(), c.link)
	}
}

// a release.json or .toc file on another host is never downloaded.
func Test_GithubAPI__response_urls_on_another_host(t *testing.T) {
	releases := `[{"name": "1.2.4", "tag_name": "1.2.4", "published_at": "2026-01-01T00:00:00Z", "assets": [
		{"name": "EveryAddon-1.2.4.zip", "state": "uploaded", "content_type": "application/zip",
		 "browser_download_url": "https://github.com/a/b/releases/download/1.2.4/EveryAddon-1.2.4.zip"},
		{"name": "release.json", "state": "uploaded", "content_type": "application/json",
		 "browser_download_url": "https://example.org/release.json"}]}]`
	contents := `[{"name": "EveryAddon.toc", "type": "file", "download_url": "https://example.org/EveryAddon.toc"}]`
	app, ft := host_app(t, map[string]http_utils.Fixture{
		github_release_list_url("a/b"):              {Body: []byte(releases)},
		"https://api.github.com/repos/a/b/contents": {Body: []byte(contents)},
		"https://example.org/release.json":          {Body: []byte(`{"releases": []}`)},
		"https://example.org/EveryAddon.toc":        {Body: []byte("## Interface: 110000\n")},
	})
	(&GithubAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "a/b"})
	(&GithubAPI{}).FindAddon(app, "a/b")
	assert.NotContains(t, ft.Requested(), "https://example.org/release.json")
	assert.NotContains(t, ft.Requested(), "https://example.org/EveryAddon.toc")
}

// --- token

// the token is sent to GitHub's API and not to the host a release.json is fetched from.
func Test_github_token__api_only(t *testing.T) {
	release_json := "https://github.com/a/b/releases/download/1.2.4/release.json"
	release_json_storage := "https://release-assets.githubusercontent.com/github-production-release-asset/1/2"
	releases := `[{"name": "1.2.4", "tag_name": "1.2.4", "published_at": "2026-01-01T00:00:00Z", "assets": [
		{"name": "EveryAddon-1.2.4.zip", "state": "uploaded", "content_type": "application/zip",
		 "browser_download_url": "https://github.com/a/b/releases/download/1.2.4/EveryAddon-1.2.4.zip"},
		{"name": "release.json", "state": "uploaded", "content_type": "application/json",
		 "browser_download_url": "` + release_json + `"}]}]`
	app, ft := egress_app(t, map[string]http_utils.Fixture{
		github_release_list_url("a/b"): {Body: []byte(releases)},
		release_json:                   {Status: http.StatusFound, Header: http.Header{"Location": {release_json_storage}}},
		release_json_storage:           {Body: []byte(`{"releases": []}`)},
	})
	RegisterGithubToken(app, func(string) string { return " t0k3n\n" })

	_, err := (&GithubAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "a/b"})
	assert.NoError(t, err)
	assert.Equal(t, []string{github_release_list_url("a/b"), release_json, release_json_storage}, ft.Requested())
	actual := ft.RequestHeaders()
	assert.Equal(t, "Bearer t0k3n", actual[0].Get("Authorization"))
	assert.Empty(t, actual[1].Get("Authorization"))
	assert.Empty(t, actual[2].Get("Authorization"))
	assert.NotContains(t, github_headers(), "Authorization")
}

func Test_RegisterGithubToken__unset(t *testing.T) {
	app, ft := egress_app(t, map[string]http_utils.Fixture{github_release_list_url("a/b"): {Body: []byte("[]")}})
	RegisterGithubToken(app, func(string) string { return "  " })
	(&GithubAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "a/b"})
	assert.Empty(t, ft.RequestHeaders()[0].Get("Authorization"))
}

// --- starting

// strongbox allows its hosts when it starts.
func Test_Start__allows_hosts(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	given := "https://raw.githubusercontent.com/a/b/main/x.json"
	app := core.NewApp()
	go app.ProcessUpdateLoop()
	ft := http_utils.NewFixtureTransport(map[string]http_utils.Fixture{given: {}})
	app.SetNetwork(ft)
	t.Cleanup(func() {
		app.WaitForJobs()
		app.Stop()
	})

	_, err := app.Download(given, nil, MAX_API_BYTES)
	assert.ErrorIs(t, err, http_utils.ErrEgressRefused, "nothing is allowed before strongbox starts")
	assert.NoError(t, Start(app))
	app.WaitForJobs()
	_, err = app.Download(given, nil, MAX_API_BYTES)
	assert.NoError(t, err)
	assert.True(t, slices.Contains(ft.Requested(), given))
}

// a link's `url` is checked as well as its `direct_asset_url`, which redirects to it.
func Test_GitlabAPI_ExpandSummary__link_url_on_another_host(t *testing.T) {
	given := map[string]any{"name": "Nitro-retail.zip", "link_type": "package", "external": false,
		"url": "https://example.org/Nitro-retail.zip", "direct_asset_url": "https://gitlab.com/woblight/nitro/-/releases/v1.0/downloads/Nitro-retail.zip"}
	app, _ := host_app(t, map[string]http_utils.Fixture{
		gitlab_api_url("woblight/nitro") + "/releases": gitlab_release_list(t, given),
	})
	var actual []SourceUpdate
	log := capture_log(func() {
		actual, _ = (&GitlabAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "woblight/nitro"})
	})
	assert.Empty(t, actual)
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, "woblight/nitro")
	assert.Contains(t, log, "example.org")
}

// an asset on another host is removed before classification, so it cannot be counted as a
// release with files to install.
func Test_GithubAPI_FindAddon__only_assets_on_another_host(t *testing.T) {
	releases := []map[string]any{{
		"name": "1.0", "tag_name": "1.0", "html_url": "https://github.com/owner/repo/releases/tag/1.0", "published_at": "2021-06-01T00:00:00Z",
		"assets": []map[string]any{{"name": "EveryAddon-1.0-retail.zip", "state": "uploaded", "content_type": "application/zip",
			"browser_download_url": "https://example.org/EveryAddon-1.0-retail.zip"}},
	}}
	app, _ := host_app(t, map[string]http_utils.Fixture{
		github_release_list_url("owner/repo"):              json_fixture(t, releases),
		"https://api.github.com/repos/owner/repo/contents": {Body: []byte("[]")},
	})
	_, err := (&GithubAPI{}).FindAddon(app, "owner/repo")
	assert.ErrorIs(t, err, ErrNotFound)
}

// the token is read once, when it is registered: changing the environment afterwards
// changes nothing.
func Test_RegisterGithubToken__read_once(t *testing.T) {
	app, ft := egress_app(t, map[string]http_utils.Fixture{github_release_list_url("a/b"): {Body: []byte("[]")}})
	value := "first"
	reads := 0
	RegisterGithubToken(app, func(string) string { reads++; return value })
	value = "second"

	(&GithubAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "a/b"})
	assert.Equal(t, 1, reads)
	assert.Equal(t, "Bearer first", ft.RequestHeaders()[0].Get("Authorization"))
}

// links strongbox never uses are not checked, so they are not warned about.
func Test_GitlabAPI_ExpandSummary__unused_links_not_warned(t *testing.T) {
	app, _ := host_app(t, map[string]http_utils.Fixture{
		gitlab_nitro_releases: gitlab_release_list(t,
			map[string]any{"name": "Nitro-retail.zip", "url": "https://gitlab.com/woblight/nitro/-/releases/v1.0/downloads/Nitro-retail.zip", "link_type": "package"},
			map[string]any{"name": "Docs", "url": "https://example.org/docs", "link_type": "runbook"},
			map[string]any{"name": "Mirror", "url": "https://example.org/Nitro.zip", "link_type": "package", "external": true},
		),
	})
	var actual []SourceUpdate
	log := capture_log(func() { actual, _ = (&GitlabAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "woblight/nitro"}) })
	assert.Len(t, actual, 1)
	assert.NotContains(t, log, "level=WARN")
}

// an update whose download is not on a host of its source is excluded, with a warning
// naming the host. WoWInterface updates have no earlier filter.
func Test_keep_allowed_downloads(t *testing.T) {
	allowed := su("1.0", GAMETRACK_RETAIL)
	allowed.DownloadURL = "https://cdn.wowinterface.com/downloads/getfile.php?id=1"
	given := []SourceUpdate{su("2.0", GAMETRACK_RETAIL), allowed}

	var actual []SourceUpdate
	log := capture_log(func() { actual = keep_allowed_downloads(SOURCE_WOWI, ExpandRequest{SourceID: "1"}, given) })

	expected := []string{"1.0"}
	actual_versions := []string{}
	for _, u := range actual {
		actual_versions = append(actual_versions, u.Version)
	}
	assert.Equal(t, expected, actual_versions)
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, "host=example.org")
}
