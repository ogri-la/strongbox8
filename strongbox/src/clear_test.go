package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"testing/quick"

	"github.com/stretchr/testify/assert"
)

func touch(t *testing.T, path string) string {
	t.Helper()
	assert.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	return path
}

func Test_ClearAddonZips(t *testing.T) {
	app, path, _ := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}})
	deleted := []string{touch(t, filepath.Join(path, "everyaddon--1-2-3.zip")), touch(t, filepath.Join(path, "other--v2.zip"))}
	kept := []string{
		touch(t, filepath.Join(path, "My Backup.zip")),
		touch(t, filepath.Join(path, "My--Backup.zip")),
		touch(t, filepath.Join(path, "everyaddon.zip")),
		touch(t, filepath.Join(path, "EveryAddon", "old--1.zip")),
	}
	assert.NoError(t, os.Mkdir(filepath.Join(path, "dir--1.zip"), 0o755))

	assert.NoError(t, ClearAddonZips(app))
	for _, p := range deleted {
		assert.NoFileExists(t, p)
	}
	for _, p := range kept {
		assert.FileExists(t, p)
	}
	assert.DirExists(t, filepath.Join(path, "dir--1.zip"))
	assert.Len(t, addon_results(app), 1)
}

// every name a download is saved under is one that is cleared.
func Test_is_downloaded_zip__covers_every_download(t *testing.T) {
	assert.NoError(t, quick.Check(func(name string, version string) bool {
		return is_downloaded_zip(downloaded_addon_fname(name, version))
	}, &quick.Config{MaxCount: 2000}))
	assert.True(t, is_downloaded_zip(downloaded_addon_fname("Every_Addon — Größe", "v1.2.3-Beta_4")))
}

func Test_ClearCatalogues(t *testing.T) {
	app := test_app_with_settings(t, NewSettings())
	// the user catalogue is safe even when both directories are the same one
	user_catalogue := touch(t, filepath.Join(filepath.Dir(CataloguePath(app, "short")), "user-catalogue.json"))
	app.State().SetKeyAnyVal("strongbox.paths.user-catalogue-file", user_catalogue)
	short, full := touch(t, CataloguePath(app, "short")), touch(t, CataloguePath(app, "full"))
	catalogue_to_state(app, Catalogue{AddonSummaryList: []CatalogueAddon{everyaddon_ca}}, Catalogue{})

	assert.NoError(t, ClearCatalogues(app))
	assert.NoFileExists(t, short)
	assert.NoFileExists(t, full)
	assert.FileExists(t, user_catalogue)
	assert.NotNil(t, app.GetResult("catalogue-addon:"+everyaddon_ca.Key()), "still loaded")
}

func Test_ClearAll__no_addons_dir(t *testing.T) {
	app := test_app_with_settings(t, NewSettings())
	given := touch(t, CataloguePath(app, "short"))
	assert.NoError(t, ClearAll(app))
	assert.NoFileExists(t, given)
}

func Test_ClearAll(t *testing.T) {
	app, path, _ := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}})
	given := []string{touch(t, CataloguePath(app, "short")), touch(t, filepath.Join(path, "everyaddon--1-2-3.zip"))}
	cache_dir := t.TempDir()
	given = append(given, touch(t, filepath.Join(cache_dir, "cache", "abc")))
	app.State().SetKeyAnyVal("app.data-dir", cache_dir)
	given = append(given, touch(t, filepath.Join(core.LogDir(cache_dir), "strongbox-1.log")))
	app.HTTPClient.Transport = &http_utils.FileCachingRequest{Dir: filepath.Join(cache_dir, "cache")}
	assert.NoError(t, ClearAll(app))
	for _, p := range given {
		assert.NoFileExists(t, p)
	}
}

// --- refresh

// returns the "refresh" service's function.
func call_service(t *testing.T, app *core.App, id string) {
	t.Helper()
	for _, group := range provider() {
		for _, s := range group.ServiceList {
			if s.ID == id {
				assert.NoError(t, s.Fn(app, core.ServiceFnArgs{}).Err)
				app.WaitForJobs()
				return
			}
		}
	}
	t.Fatalf("no such service: %s", id)
}

// returns an app that caches responses, with EveryAddon 1.2.3 installed and "1.2.4" released.
func caching_app(t *testing.T) (*core.App, *http_utils.FixtureTransport) {
	t.Helper()
	app, _, ft := app_with_installed(t, map[string]http_utils.Fixture{
		CAT_SHORT.Source:               {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "EveryAddon")))},
		github_release_list_url("a/b"): {Body: []byte(github_releases_json("1.2.4", "retail")), Header: http.Header{"Etag": {`"1"`}}},
	}, test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.2.3"})
	apply_settings(app, func(s Settings) Settings { s.Preferences.CheckForUpdate = false; return s })
	app.HTTPClient.Transport = &http_utils.FileCachingRequest{Dir: filepath.Join(t.TempDir(), "cache"), Next: ft, Allow: func(*url.URL) error { return nil }}
	Refresh(app)
	assert.Equal(t, "1.2.4", offered_version(app))
	return app, ft
}

func offered_version(app *core.App) string {
	if su := addon_results(app)[0].Item.(Addon).SourceUpdate; su != nil {
		return su.Version
	}
	return ""
}

func Test_refresh_service__asks_again(t *testing.T) {
	app, ft := caching_app(t)
	ft.Set(github_release_list_url("a/b"), http_utils.Fixture{Body: []byte(github_releases_json("1.2.5", "retail"))})

	Refresh(app)
	assert.Equal(t, "1.2.4", offered_version(app), "the refresh at startup uses the stored response")
	call_service(t, app, SERVICE_ID_REFRESH)
	assert.Equal(t, "1.2.5", offered_version(app))
}

// with the request limit reached, updates found earlier are still offered.
func Test_refresh_service__request_limit_reached(t *testing.T) {
	app, ft := caching_app(t)
	ft.Set(github_release_list_url("a/b"), http_utils.Fixture{Status: 403, Header: http.Header{"X-Ratelimit-Remaining": {"0"}}})
	log := capture_log(func() { call_service(t, app, SERVICE_ID_REFRESH) })
	assert.Equal(t, "1.2.4", offered_version(app))
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, "request limit is reached")
}
