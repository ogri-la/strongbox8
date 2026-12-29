package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
)

func Test_game_track_mismatch(t *testing.T) {
	strict := AddonsDir{GameTrackID: GAMETRACK_RETAIL, Strict: true}
	relaxed := AddonsDir{GameTrackID: GAMETRACK_RETAIL}
	for _, given := range []struct {
		ad          AddonsDir
		game_tracks mapset.Set[GameTrackID]
		expected    string
	}{
		{strict, mapset.NewSet(GAMETRACK_RETAIL, GAMETRACK_CLASSIC), ""},
		{relaxed, mapset.NewSet(GAMETRACK_RETAIL), ""},
		{strict, mapset.NewSet(GAMETRACK_CLASSIC), "x is for Classic and the addons directory is for Retail"},
		{relaxed, mapset.NewSet(GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC), "x is for Classic and the addons directory is for Retail"},
		{strict, mapset.NewSet(GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC), "x is for Classic and Classic (TBC) and the addons directory is for Retail"},
		{relaxed, mapset.NewSet(GAMETRACK_FOREVER), "x is for Forever and the addons directory is for Retail"},
		{relaxed, mapset.NewSet[GameTrackID](), "the game tracks of x are not known and the addons directory is for Retail"},
	} {
		assert.Equal(t, given.expected, game_track_mismatch("x", given.ad, given.game_tracks))
	}
}

// returns an app whose only addons dir is for `game_track`, recording its log.
func game_track_app(t *testing.T, routes map[string]http_utils.Fixture, game_track GameTrackID, strict bool) (*core.App, string) {
	t.Helper()
	app, path, _ := app_with_installed(t, routes)
	apply_settings(app, func(s Settings) Settings {
		s.AddonsDirList[0].GameTrackID = game_track
		s.AddonsDirList[0].Strict = strict
		return s
	})
	record_log(t, app)
	return app, path
}

// returns the routes of everyaddon at "1.2.4" with only a classic release.
func classic_routes(t *testing.T) map[string]http_utils.Fixture {
	t.Helper()
	routes := map[string]http_utils.Fixture{}
	for url, fixture := range everyaddon_routes(t, "1.2.4") {
		routes[strings.ReplaceAll(url, "-retail", "-classic")] = fixture
	}
	routes[github_release_list_url("a/b")] = http_utils.Fixture{Body: []byte(github_releases_json("1.2.4", "classic"))}
	routes["https://api.github.com/repos/a/b"] = http_utils.Fixture{Body: []byte(`{"name": "b", "full_name": "a/b"}`)}
	routes["https://api.github.com/repos/a/b/contents"] = http_utils.Fixture{Body: []byte(`[]`)}
	return routes
}

func Test_game_track__search_and_url(t *testing.T) {
	for label, install := range map[string]func(app *core.App) error{
		"search": func(app *core.App) error { return InstallCatalogueAddon(app, everyaddon_ca) },
		"url":    func(app *core.App) error { return InstallAddonFromURL(app, "https://github.com/a/b") },
	} {
		t.Run(label+", strict", func(t *testing.T) {
			app, path := game_track_app(t, classic_routes(t), GAMETRACK_RETAIL, true)
			err := install(app)
			assert.ErrorContains(t, err, "no 'Retail' release found on github. it has releases for 'Classic'.")
			assert.Empty(t, test_dir_contents(t, path))
			assert.Empty(t, loaded_user_catalogue(app).AddonSummaryList)
		})
		t.Run(label+", relaxed", func(t *testing.T) {
			app, _ := game_track_app(t, classic_routes(t), GAMETRACK_RETAIL, false)
			assert.NoError(t, install(app))
			log := messages_about(app, only_id(t, app), slog.LevelWarn)
			assert.Len(t, log, 1)
			assert.Contains(t, log[0], "is for Classic and the addons directory is for Retail")
		})
		t.Run(label+", its own", func(t *testing.T) {
			app, _ := game_track_app(t, classic_routes(t), GAMETRACK_CLASSIC, true)
			assert.NoError(t, install(app))
			assert.Empty(t, messages_about(app, only_id(t, app), slog.LevelWarn))
		})
	}
}

func Test_game_track__zip(t *testing.T) {
	classic := test_addon_spec{DirList: []string{"EveryAddon"}, InterfaceVersion: "11507"}
	unknown := test_addon_spec{DirList: []string{"EveryAddon"}, InterfaceVersion: "00000"}

	t.Run("strict and unsuitable", func(t *testing.T) {
		app, path := game_track_app(t, nil, GAMETRACK_RETAIL, true)
		given := zip_of(t, classic)
		assert.ErrorContains(t, InstallAddonFromZip(app, given), "the zip file is for Classic and the addons directory is for Retail")
		assert.Empty(t, test_dir_contents(t, path))
		assert.FileExists(t, given)
	})
	t.Run("strict and not known", func(t *testing.T) {
		app, path := game_track_app(t, nil, GAMETRACK_RETAIL, true)
		assert.ErrorContains(t, InstallAddonFromZip(app, zip_of(t, unknown)), "game tracks of the zip file are not known")
		assert.Empty(t, test_dir_contents(t, path))
	})
	t.Run("relaxed", func(t *testing.T) {
		for _, given := range []test_addon_spec{classic, unknown} {
			app, _ := game_track_app(t, nil, GAMETRACK_RETAIL, false)
			assert.NoError(t, InstallAddonFromZip(app, zip_of(t, given)))
			assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))
		}
	})
	t.Run("suitable", func(t *testing.T) {
		app, _ := game_track_app(t, nil, GAMETRACK_CLASSIC, true)
		assert.NoError(t, InstallAddonFromZip(app, zip_of(t, classic)))
		assert.Equal(t, "", row_warnings(app, only_id(t, app)))
	})
	t.Run("an invalid zip is refused for what is wrong with it", func(t *testing.T) {
		app, _ := game_track_app(t, nil, GAMETRACK_RETAIL, true)
		given := filepath.Join(t.TempDir(), "x.zip")
		assert.NoError(t, os.WriteFile(given, []byte("not a zip"), 0o644))
		err := InstallAddonFromZip(app, given)
		assert.ErrorContains(t, err, "not a valid zip file")
		assert.NotContains(t, err.Error(), "game track")
	})
}

func Test_zip_game_tracks(t *testing.T) {
	big := "## Interface: 110000\n" + strings.Repeat("# x\n", int(MAX_SMALL_FILE/4))
	for label, given := range map[string]struct {
		tree     test_file_tree
		expected []GameTrackID
	}{
		"one of several directories": {test_file_tree{"A/A.toc": "## Interface: 11507", "B/B.toc": "## Interface: 110000"}, []GameTrackID{GAMETRACK_CLASSIC, GAMETRACK_RETAIL}},
		"from the file name":         {test_file_tree{"A/A_Vanilla.toc": "## Title: A"}, []GameTrackID{GAMETRACK_CLASSIC}},
		"a byte order mark":          {test_file_tree{"A/A.toc": "\uFEFF## Interface: 11507"}, []GameTrackID{GAMETRACK_CLASSIC}},
		"deeper files are not read":  {test_file_tree{"A/A.toc": "## Title: A", "A/Libs/L.toc": "## Interface: 11507"}, []GameTrackID{}},
		"too large":                  {test_file_tree{"A/A.toc": big}, []GameTrackID{}},
	} {
		t.Run(label, func(t *testing.T) {
			zipfile := filepath.Join(t.TempDir(), "x.zip")
			test_write_zip(t, zipfile, given.tree)
			actual, err := zip_game_tracks(zipfile)
			assert.NoError(t, err)
			assert.ElementsMatch(t, given.expected, actual.ToSlice())
		})
	}
}

// a release says which game tracks it is for, so the .toc files in a downloaded zip are not asked.
func Test_game_track__downloaded_zip_not_checked(t *testing.T) {
	routes := everyaddon_routes(t, "1.2.4")
	zip_bytes, _ := os.ReadFile(zip_of(t, test_addon_spec{DirList: []string{"EveryAddon"}, InterfaceVersion: "11507"}))
	routes["https://github.com/a/b/releases/download/1.2.4/EveryAddon-1.2.4-retail.zip"] = http_utils.Fixture{Body: zip_bytes}
	app, _ := game_track_app(t, routes, GAMETRACK_RETAIL, true)
	assert.NoError(t, InstallCatalogueAddon(app, everyaddon_ca))
	assert.Equal(t, "", row_warnings(app, only_id(t, app)))
}
