package strongbox

import (
	"archive/zip"
	"bw/core"
	"bw/http_utils"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
)

// a reader of `n` bytes that need not be held in memory.
func sized_stream(n int64) func() io.Reader {
	return func() io.Reader { return io.LimitReader(rand.NewChaCha8([32]byte{}), n) }
}

// writes an addon zip for `spec` to `zip_path`, padded with a stored file of `n` random
// bytes so the zip is a little over `n` bytes.
func test_write_large_addon_zip(t *testing.T, zip_path string, spec test_addon_spec, n int64) {
	t.Helper()
	fh, err := os.Create(zip_path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	zw := zip.NewWriter(fh)
	for rel_path, content := range test_addon_tree(spec) {
		w, err := zw.Create(rel_path)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, content)
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: spec.DirList[0] + "/media.bin", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(w, sized_stream(n)()); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// returns the names in `dir` that are downloads or partial downloads.
func download_leftovers(t *testing.T, dir string) []string {
	t.Helper()
	out := []string{}
	for _, name := range test_dir_contents(t, dir) {
		if strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".part") {
			out = append(out, name)
		}
	}
	return out
}

const everyaddon_124_url = "https://github.com/a/b/releases/download/1.2.4/EveryAddon-1.2.4-retail.zip"

// returns an app with EveryAddon 1.2.3 installed and 1.2.4 offered, its zip answered by
// `zip_fixture`, and the update's result ID.
func app_with_update(t *testing.T, zip_fixture http_utils.Fixture) (*core.App, string, string) {
	t.Helper()
	routes := everyaddon_routes(t, "1.2.4")
	routes[everyaddon_124_url] = zip_fixture
	app, path, _ := app_with_installed(t, routes,
		test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.2.3", GroupID: "https://github.com/a/b"})
	CheckForUpdates(app)
	r := addon_results(app)[0]
	assert.True(t, Updateable(r.Item.(Addon)))
	return app, path, r.ID
}

func Test_UpdateAddons__zip_over_cap(t *testing.T) {
	cases := []struct {
		name    string
		fixture http_utils.Fixture
	}{
		{"60 MiB, no content length", http_utils.Fixture{Stream: sized_stream(60 << 20)}},
		{"60 MiB declared", http_utils.Fixture{Stream: sized_stream(60 << 20), ContentLength: 60 << 20}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app, path, id := app_with_update(t, c.fixture)

			err := UpdateAddons(app, []string{id})
			assert.ErrorIs(t, err, http_utils.ErrTooLarge)
			assert.ErrorContains(t, err, "larger than the 50 MiB strongbox allows")
			assert.Empty(t, download_leftovers(t, path))
			top, _ := read_nfo(t, MakeAddonsDir(path), "EveryAddon").Top()
			assert.Equal(t, "1.2.3", top.InstalledVersion)
		})
	}
}

func Test_UpdateAddons__zip_under_cap(t *testing.T) {
	zip_path := filepath.Join(t.TempDir(), "large.zip")
	test_write_large_addon_zip(t, zip_path, test_addon_spec{DirList: []string{"EveryAddon"}, Version: "1.2.4"}, 37<<20)
	zip_bytes, err := os.ReadFile(zip_path)
	assert.NoError(t, err)
	app, path, id := app_with_update(t, http_utils.Fixture{Body: zip_bytes})

	assert.NoError(t, UpdateAddons(app, []string{id}))
	top, _ := read_nfo(t, MakeAddonsDir(path), "EveryAddon").Top()
	assert.Equal(t, "1.2.4", top.InstalledVersion)
	info, err := os.Stat(filepath.Join(path, "EveryAddon", "media.bin"))
	assert.NoError(t, err)
	assert.Equal(t, int64(37<<20), info.Size())
}

// an oversized response fails one addon's check, logged at WARN, and the others are checked.
func Test_CheckForUpdates__api_response_over_cap(t *testing.T) {
	app, _, _ := app_with_installed(t, map[string]http_utils.Fixture{
		github_release_list_url("a/b"): {Stream: sized_stream(20 << 20)},
		github_release_list_url("c/d"): {Body: []byte(github_releases_json("2.0", "retail"))},
	},
		test_addon_spec{DirList: []string{"Broken"}, Source: SOURCE_GITHUB, SourceID: "a/b"},
		test_addon_spec{DirList: []string{"Working"}, Source: SOURCE_GITHUB, SourceID: "c/d"})

	actual := capture_log(func() { CheckForUpdates(app) })
	assert.Contains(t, actual, "level=WARN")
	assert.Contains(t, actual, "addon=Broken")
	assert.Contains(t, actual, "16 MiB")
	assert.True(t, addon_result_by_label(t, app, "Working").Tags.Contains(core.TAG_HAS_UPDATE))
}

// a catalogue over its cap is not written, and any local copy is kept.
func Test_download_catalogue__over_cap(t *testing.T) {
	app := core.NewApp()
	d := core.MakeMapDownloaderBytes(map[string][]byte{CAT_WOWI.Source: []byte("[]")})
	app.Downloader = d
	local_path := filepath.Join(t.TempDir(), "wowinterface-catalogue.json")
	os.WriteFile(local_path, []byte("previous"), 0o644)

	assert.NoError(t, download_catalogue(app, CAT_WOWI, local_path, true, time.Now()))
	assert.Equal(t, []int64{MAX_CATALOGUE_BYTES}, d.RequestedMaxList)

	app.SetNetwork(http_utils.NewFixtureTransport(map[string]http_utils.Fixture{CAT_WOWI.Source: {Stream: sized_stream(MAX_CATALOGUE_BYTES + 1)}}))
	app.AllowHosts(AllowedHosts()...)
	app.Downloader = &core.HTTPDownloader{}
	err := download_catalogue(app, CAT_WOWI, local_path, true, time.Now())
	assert.ErrorIs(t, err, http_utils.ErrTooLarge)
	actual, _ := os.ReadFile(local_path)
	assert.Equal(t, "previous", string(actual))
	assert.Equal(t, []string{"wowinterface-catalogue.json"}, test_dir_contents(t, filepath.Dir(local_path)))
}

// a downloader that makes real requests through the app's client and records the maximum
// each URL was requested with.
type recording_downloader struct {
	inner   core.HTTPDownloader
	max_map map[string]int64
}

func (d *recording_downloader) Download(app *core.App, url string, headers map[string]string, max_size int64) (*http_utils.ResponseWrapper, error) {
	d.max_map[url] = max_size
	return d.inner.Download(app, url, headers, max_size)
}

func (d *recording_downloader) DownloadFile(app *core.App, url string, output_path string, max_size int64, on_progress http_utils.ProgressFn) error {
	d.max_map[url] = max_size
	return d.inner.DownloadFile(app, url, output_path, max_size, on_progress)
}

// each kind of request is made with its own maximum.
func Test_download_caps__per_request(t *testing.T) {
	routes := gitlab_routes(t)
	routes["https://gitlab.com/api/v4/projects/woblight%2Fnitro/repository/tree"] = json_fixture(t, []map[string]any{{"id": "abc", "name": "Nitro.toc", "type": "blob", "path": "Nitro.toc"}})
	routes["https://gitlab.com/api/v4/projects/woblight%2Fnitro/repository/blobs/abc"] = json_fixture(t, map[string]any{"content": "IyMgSW50ZXJmYWNlOiA5MDAwNQo="})
	routes[github_release_list_url("Aviana/HealComm")] = fixture("v7/github-repo-releases--no-game-tracks.json")
	routes["https://api.github.com/repos/Aviana/HealComm/contents"] = json_fixture(t, []map[string]any{
		{"name": "Addon.toc", "type": "file", "download_url": "https://raw.githubusercontent.com/Aviana/HealComm/master/Addon.toc"}})
	routes["https://raw.githubusercontent.com/Aviana/HealComm/master/Addon.toc"] = http_utils.Fixture{Body: []byte("## Interface: 20501\n")}
	routes[wowinterface_release_url("25079")] = fixture("v7/wowinterface-api--addon-details.json")
	routes[STRONGBOX_RELEASES_URL] = fixture("v7/github-repo-releases--strongbox.json")
	settings := NewSettings()
	settings.Preferences.CheckForUpdate = true
	app := test_app_with_settings(t, settings)
	app.HTTPClient.Transport = http_utils.NewFixtureTransport(routes)
	d := &recording_downloader{max_map: map[string]int64{}}
	app.Downloader = d

	_, err := (&GitlabAPI{}).FindAddon(app, "woblight/nitro")
	assert.NoError(t, err)
	_, err = (&GithubAPI{}).FindAddon(app, "Aviana/HealComm")
	assert.NoError(t, err)
	_, err = (&WowinterfaceAPI{}).ExpandSummary(app, ExpandRequest{SourceID: "25079", KnownGameTracks: mapset.NewSet(GAMETRACK_RETAIL)})
	assert.NoError(t, err)
	CheckForStrongboxUpdate(app)

	expected := map[string]int64{
		"https://gitlab.com/api/v4/projects/woblight%2Fnitro":                      MAX_API_BYTES,
		"https://gitlab.com/api/v4/projects/woblight%2Fnitro/releases":             MAX_API_BYTES,
		"https://gitlab.com/api/v4/projects/woblight%2Fnitro/repository/tree":      MAX_API_BYTES,
		"https://gitlab.com/api/v4/projects/woblight%2Fnitro/repository/blobs/abc": MAX_SMALL_FILE,
		github_release_list_url("Aviana/HealComm"):                                 MAX_API_BYTES,
		"https://api.github.com/repos/Aviana/HealComm/contents":                    MAX_API_BYTES,
		"https://raw.githubusercontent.com/Aviana/HealComm/master/Addon.toc":       MAX_SMALL_FILE,
		wowinterface_release_url("25079"):                                          MAX_API_BYTES,
		STRONGBOX_RELEASES_URL:                                                     MAX_API_BYTES,
	}
	for url, max_size := range d.max_map {
		assert.Contains(t, expected, url, "a request this test does not expect")
		assert.Equal(t, expected[url], max_size, url)
	}
	for url := range expected {
		assert.Contains(t, d.max_map, url, "not requested")
	}
}

// a download whose install is refused is deleted.
func Test_InstallCatalogueAddon__refused_download_deleted(t *testing.T) {
	app, path, _ := app_with_installed(t, everyaddon_routes(t, "1.2.3"), test_addon_spec{DirList: []string{"EveryAddon"}, Version: "0.1"})
	os.MkdirAll(filepath.Join(path, "EveryAddon", ".git"), 0o755)
	catalogue_to_state(app, Catalogue{AddonSummaryList: []CatalogueAddon{everyaddon_ca}}, Catalogue{})

	assert.ErrorContains(t, InstallCatalogueAddon(app, everyaddon_ca), "ignored")
	assert.Empty(t, download_leftovers(t, path))
}
