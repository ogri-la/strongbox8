package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// records what is logged in the log of `app` until the test ends.
func record_log(t *testing.T, app *core.App) {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	slog.SetDefault(slog.New(app.LogHandler(slog.DiscardHandler)))
}

// returns the warnings counted for the result `id` and those below it, as its row shows them.
func row_warnings(app *core.App, id string) string {
	by_id, _ := app.LogCounts()
	total := by_id[id]
	for _, child := range core.DescendentIDs(app.State().GetResults(), id).ToSlice() {
		total = total.Add(by_id[child])
	}
	return total.String()
}

// returns the text of each message at `level` and above about the result `id` or one below it.
func messages_about(app *core.App, id string, level slog.Level) []string {
	id_set := core.DescendentIDs(app.State().GetResults(), id)
	id_set.Add(id)
	out := []string{}
	for _, item := range app.Log() {
		if item.Level >= level && id_set.Contains(item.Meta.ItemID) {
			out = append(out, item.Message)
		}
	}
	return out
}

func only_id(t *testing.T, app *core.App) string {
	t.Helper()
	r, _ := only_addon(t, app)
	return r.ID
}

func Test_log__load_problems_are_about_what_they_are_in(t *testing.T) {
	app, path := app_with_damaged_addon(t, nil, `{}`)
	record_log(t, app)
	assert.NoError(t, os.Mkdir(filepath.Join(path, "NotAnAddon"), 0o755))
	assert.NoError(t, os.Mkdir(filepath.Join(path, "Bad\nName"), 0o755))
	assert.NoError(t, os.Symlink("nowhere", filepath.Join(path, "EveryAddon", "EveryAddon_Vanilla.toc")))
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))

	id := only_id(t, app)
	by_id, _ := app.LogCounts()
	assert.Equal(t, core.LogCount{}, by_id[id], "the directory's, not the addon's")
	assert.NotZero(t, by_id[id+"/EveryAddon"].Warn)
	log := strings.Join(messages_about(app, id, slog.LevelWarn), "\n")
	assert.Contains(t, log, "its nfo (metadata) file cannot be used")

	assert.Equal(t, 2, by_id[path].Warn)
	log = ""
	for _, item := range app.Log() {
		if item.Meta.ItemID == path {
			log += item.Message
		}
	}
	assert.Contains(t, log, `"NotAnAddon"`)
	assert.Contains(t, log, `"Bad\nName"`)
}

func Test_log__unreadable_toc(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	app, path, _ := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}})
	record_log(t, app)
	toc := filepath.Join(path, "EveryAddon", "EveryAddon_Vanilla.toc")
	assert.NoError(t, os.WriteFile(toc, []byte("## Interface: 11507"), 0o000))
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))
	assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))
	assert.Contains(t, messages_about(app, only_id(t, app), slog.LevelWarn)[0], "skipping 'EveryAddon_Vanilla.toc'")
}

func Test_log__no_title_is_not_a_warning(t *testing.T) {
	app, path, _ := app_with_installed(t, nil)
	record_log(t, app)
	test_write_tree(t, path, test_file_tree{"NoTitle/NoTitle.toc": "## Interface: 110000"})
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))
	_, total := app.LogCounts()
	assert.Equal(t, "", total.String())
}

// reading the addons to plan an install does not report what loading them already has.
func Test_log__planning_an_install(t *testing.T) {
	app, path := app_with_damaged_addon(t, nil, `{}`)
	record_log(t, app)
	assert.NoError(t, InstallAddonFromZip(app, zip_of(t, test_addon_spec{DirList: []string{"Other"}})))
	damaged := 0
	for _, item := range app.Log() {
		if strings.Contains(item.Message, "cannot be used") {
			damaged++
		}
	}
	assert.Equal(t, 1, damaged, "logged by the reload only: %s", path)
}

func Test_log__fix_metadata_clears_the_warning(t *testing.T) {
	app, path := app_with_damaged_addon(t, nil, `{}`)
	record_log(t, app)
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))
	r, _ := only_addon(t, app)
	assert.Equal(t, "1 warning", row_warnings(app, r.ID))
	assert.NoError(t, FixAddonMetadata(app, []*core.Result{r}))
	assert.Equal(t, "", row_warnings(app, only_id(t, app)))
	_, total := app.LogCounts()
	assert.Equal(t, "", total.String())
}

// a problem fixed outside strongbox is gone after a refresh, one that is not is still there.
func Test_log__refresh_restarts_counts(t *testing.T) {
	app, path := app_with_damaged_addon(t, map[string]http_utils.Fixture{CAT_SHORT.Source: {Body: []byte(catalogue_json())}}, `{}`)
	apply_settings(app, func(s Settings) Settings { s.Preferences.CheckForUpdate = false; return s })
	record_log(t, app)
	call_service(t, app, SERVICE_ID_REFRESH)
	assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))
	call_service(t, app, SERVICE_ID_REFRESH)
	assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))

	assert.NoError(t, os.Remove(nfo_path(filepath.Join(path, "EveryAddon"))))
	call_service(t, app, SERVICE_ID_REFRESH)
	assert.Equal(t, "", row_warnings(app, only_id(t, app)))
}

// the refresh as strongbox starts does not forget what loading the addons found.
func Test_log__refresh_at_startup_keeps_counts(t *testing.T) {
	app, path := app_with_damaged_addon(t, map[string]http_utils.Fixture{CAT_SHORT.Source: {Body: []byte(catalogue_json())}}, `{}`)
	apply_settings(app, func(s Settings) Settings { s.Preferences.CheckForUpdate = false; return s })
	record_log(t, app)
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))
	Refresh(app)
	assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))
}

func Test_log__failed_check(t *testing.T) {
	app, _, ft := app_with_installed(t, map[string]http_utils.Fixture{github_release_list_url("a/b"): {Status: 500}},
		test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.2.3"},
		test_addon_spec{DirList: []string{"Other"}})
	record_log(t, app)
	CheckForUpdates(app)
	id := addon_result_by_label(t, app, "EveryAddon").ID
	assert.Equal(t, "1 warning", row_warnings(app, id))
	assert.Equal(t, "", row_warnings(app, addon_result_by_label(t, app, "Other").ID))

	ft.Set(github_release_list_url("a/b"), http_utils.Fixture{Body: []byte(github_releases_json("1.2.4", "retail"))})
	assert.NoError(t, CheckAddons(app, []*core.Result{app.GetResult(id)}))
	assert.Equal(t, "", row_warnings(app, id))
	assert.Len(t, messages_about(app, id, slog.LevelWarn), 1, "still in the log")
}

func Test_log__update_for_another_game_track(t *testing.T) {
	routes := map[string]http_utils.Fixture{}
	for url, fixture := range everyaddon_routes(t, "1.2.4") {
		routes[strings.ReplaceAll(url, "-retail", "-classic")] = fixture
	}
	routes[github_release_list_url("a/b")] = http_utils.Fixture{Body: []byte(github_releases_json("1.2.4", "classic"))}
	app, path, _ := app_with_installed(t, routes, test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.2.3"})
	apply_settings(app, func(s Settings) Settings { s.AddonsDirList[0].Strict = false; return s })
	relaxed := MakeAddonsDir(path)
	relaxed.Strict = false
	assert.NoError(t, ReloadAddonsDir(app, relaxed))
	record_log(t, app)
	CheckForUpdates(app)
	id := only_id(t, app)
	assert.Equal(t, []string{"the update is for Classic and the addons directory is for Retail"}, messages_about(app, id, slog.LevelWarn))
	assert.NoError(t, UpdateAddons(app, []string{id}))
	assert.Equal(t, "", row_warnings(app, id))
}

func Test_log__bundle(t *testing.T) {
	app, _, _ := app_with_installed(t, nil)
	record_log(t, app)
	zip := zip_of(t, test_addon_spec{DirList: []string{"Auc-Advanced", "Auc-Stat-Histogram", "BeanCounter", "Enchantrix", "SlideBar"}})
	assert.NoError(t, InstallAddonFromZip(app, zip))
	id := only_id(t, app)
	assert.Equal(t, "1 warning", row_warnings(app, id))
	assert.Contains(t, messages_about(app, id, slog.LevelWarn)[0], "also installs these addons: BeanCounter, Enchantrix, SlideBar")
}

// a refused update leaves the addon as it was, with why and what was already wrong with it.
func Test_log__failed_install_keeps_load_problems(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	app, path, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a", DirList: []string{"Alpha", "Pinned"}})
	test_gen_addon(t, path, test_addon_spec{DirList: []string{"Pinned"}, Source: SOURCE_GITHUB, SourceID: "a/p"})
	assert.NoError(t, os.WriteFile(filepath.Join(path, "Alpha", "Alpha_Vanilla.toc"), nil, 0o000))
	ad := MakeAddonsDir(path)
	assert.NoError(t, ReloadAddonsDir(app, ad))
	assert.NoError(t, PinAddons(app, []*core.Result{addon_result_by_label(t, app, "Pinned")}))
	record_log(t, app)
	assert.NoError(t, ReloadAddonsDir(app, ad))
	id := addon_result_by_label(t, app, "Alpha").ID
	assert.Equal(t, "1 warning", row_warnings(app, id))

	assert.Error(t, UpdateAddons(app, []string{id}))
	assert.Equal(t, "2 warnings", row_warnings(app, id))
	log := strings.Join(messages_about(app, id, slog.LevelWarn), "\n")
	assert.Contains(t, log, "failed to install release")
	assert.Contains(t, log, "skipping 'Alpha_Vanilla.toc'")
}

// a release on a host strongbox does not use is a warning about its addon.
func Test_log__excluded_download(t *testing.T) {
	releases := strings.ReplaceAll(github_releases_json("1.2.4", "retail"), "https://github.com/a/b/releases/download", "https://example.org")
	app, _, _ := app_with_installed(t, map[string]http_utils.Fixture{github_release_list_url("a/b"): {Body: []byte(releases)}},
		test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b"})
	record_log(t, app)
	CheckForUpdates(app)
	assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))
	assert.Contains(t, messages_about(app, only_id(t, app), slog.LevelWarn)[0], "excluding asset")
}

// installing starts the count again, so what the user should know about it is logged afterwards.
func Test_log__reinstall_of_another_version(t *testing.T) {
	app, _, _ := app_with_installed(t, everyaddon_routes(t, "1.2.4"),
		test_addon_spec{DirList: []string{"EveryAddon"}, Source: SOURCE_GITHUB, SourceID: "a/b", Version: "1.2.3"})
	CheckForUpdates(app)
	record_log(t, app)
	assert.NoError(t, ReinstallAddons(app, []string{only_id(t, app)}))
	assert.Equal(t, "1 warning", row_warnings(app, only_id(t, app)))
	assert.Contains(t, messages_about(app, only_id(t, app), slog.LevelWarn)[0], "installed version is no longer available")
}
