//go:build livenetwork

package strongbox

// installs one addon from each source through the real hosts, then checks for updates.
// needs the network, so it only runs with the `livenetwork` build tag:
//
//	go test -tags livenetwork -run Test_live ./src/

import (
	"bw/http_utils"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_live__install_and_check_each_source(t *testing.T) {
	path := test_dir(t, "AddOns")
	settings := NewSettings()
	settings.AddonsDirList = []AddonsDir{{Path: path, GameTrackID: GAMETRACK_RETAIL, Strict: false}}
	settings.Preferences.SelectedAddonsDir = path
	settings.CatalogueLocationList = []CatalogueLocation{CAT_WOWI}
	settings.Preferences.SelectedCatalogue = CAT_WOWI.Name
	app := test_app_with_settings(t, settings)
	app.AllowHosts(AllowedHosts()...)
	RegisterGithubToken(app, os.Getenv)

	given := []string{
		"https://github.com/funkydude/BugSack",
		"https://gitlab.com/woblight/nitro",
		"https://www.wowinterface.com/downloads/info3896-Atlas.html",
	}
	log := capture_log(func() {
		assert.NoError(t, LoadCatalogue(app))
		for _, url := range given {
			assert.NoError(t, InstallAddonFromURL(app, url), url)
		}
		app.WaitForJobs()
		CheckForUpdates(app)
		app.WaitForJobs()
	})
	assert.NotContains(t, log, http_utils.ErrEgressRefused.Error(), log)

	installed, err := os.ReadDir(path)
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(installed), len(given))

	cache_dir := filepath.Join(app.DataDir(), "cache")
	num_entries := 0
	assert.NoError(t, filepath.WalkDir(cache_dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), p)
			return nil
		}
		num_entries++
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), p)
		return nil
	}))
	assert.Positive(t, num_entries, "responses are cached")
}

// an addon under the zip cap installs and one over it is refused, leaving no zip behind.
func Test_live__zip_cap(t *testing.T) {
	path := test_dir(t, "AddOns")
	settings := NewSettings()
	settings.AddonsDirList = []AddonsDir{{Path: path, GameTrackID: GAMETRACK_RETAIL, Strict: false}}
	settings.Preferences.SelectedAddonsDir = path
	app := test_app_with_settings(t, settings)
	app.AllowHosts(AllowedHosts()...)
	RegisterGithubToken(app, os.Getenv)

	assert.NoError(t, InstallAddonFromURL(app, "https://github.com/RaiderIO/raiderio-addon"))
	app.WaitForJobs()
	assert.DirExists(t, filepath.Join(path, "RaiderIO"))

	err := InstallAddonFromURL(app, "https://github.com/Mortalknight/GW2_UI")
	app.WaitForJobs()
	assert.ErrorIs(t, err, http_utils.ErrTooLarge)
	assert.ErrorContains(t, err, "larger than the 50 MiB strongbox allows")
	assert.NoDirExists(t, filepath.Join(path, "GW2_UI"))
	for _, name := range test_dir_contents(t, path) {
		assert.NotContains(t, name, "gw2", "no download is left behind")
	}
}
