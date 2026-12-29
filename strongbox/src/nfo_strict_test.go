package strongbox

// nfo data is read with the rules used to write it, and nfo data naming a host that no
// longer exists is read with its own strict shape.

import (
	"bw/core"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const v7_nfo_dir = "testdata/nfofiles/v7"

// every shape strongbox 7 wrote, for every host it supported, is accepted.
func Test_parse_nfo_file__v7_fixtures(t *testing.T) {
	entry_list, err := os.ReadDir(v7_nfo_dir)
	assert.NoError(t, err)
	assert.NotEmpty(t, entry_list)
	for _, entry := range entry_list {
		given, err := os.ReadFile(filepath.Join(v7_nfo_dir, entry.Name()))
		assert.NoError(t, err)
		actual, err := parse_nfo_file(given)
		assert.NoError(t, err, entry.Name())
		assert.False(t, actual.IsEmpty(), entry.Name())
		_, err = marshal_nfo_file(actual)
		assert.NoError(t, err, "%s is written back without a validation error", entry.Name())
	}
}

func Test_parse_nfo_file__strict(t *testing.T) {
	full := func(edit func(m map[string]any)) string {
		m := map[string]any{
			"installed-version": "1.2.3", "name": "everyaddon", "group-id": "https://github.com/a/b", "primary?": true,
			"source": "github", "source-id": "a/b", "installed-game-track": "retail",
			"source-map-list": []any{map[string]any{"source": "github", "source-id": "a/b"}},
		}
		edit(m)
		b, _ := json.Marshal(m)
		return string(b)
	}
	for _, given := range []string{
		full(func(m map[string]any) { m["exec"] = "rm -rf ~" }),
		full(func(m map[string]any) { m["source-id"] = "a/b/../../c" }),
		full(func(m map[string]any) { m["source"] = "example" }),
		full(func(m map[string]any) { m["source"] = "wowinterface"; m["source-id"] = "12&x=1" }),
		full(func(m map[string]any) { m["name"] = "every\x07addon" }),
		full(func(m map[string]any) { m["installed-version"] = strings.Repeat("1", 129) }),
		full(func(m map[string]any) { m["group-id"] = strings.Repeat("g", 1025) }),
		full(func(m map[string]any) { m["installed-game-track"] = "classic-bfa" }),
		full(func(m map[string]any) {
			m["source-map-list"] = []any{map[string]any{"source": "github", "source-id": "../x"}}
		}),
		full(func(m map[string]any) {
			m["source-map-list"] = []any{map[string]any{"source": "example", "source-id": "1"}}
		}),
		full(func(m map[string]any) { delete(m, "name") }),
		`{"group-id": "x", "primary?": true, "source": "github"}`,
		`{"group-id": "x", "primary?": true, "pinned-version": "a\u0000b"}`,
		`{"group-id": "x", "exec": 1}`,
		`[{"group-id": "x", "primary?": true}, {"ignore?": true}]`,
		// legacy shapes need the keys of a full nfo and an integer source ID
		`{"group-id": "x", "primary?": true, "source": "curseforge", "source-id": 1}`,
		full(func(m map[string]any) { m["source"] = "curseforge"; m["source-id"] = "bequiet" }),
		full(func(m map[string]any) { m["source"] = "tukui"; m["source-id"] = "1&x" }),
	} {
		_, err := parse_nfo_file([]byte(given))
		assert.ErrorIs(t, err, ErrNFOInvalid, given)
	}
}

func Test_parse_nfo_file__legacy_source_map_entries_dropped(t *testing.T) {
	given := test_fixture_bytes("nfofiles/v7/wowinterface.json")
	actual, err := parse_nfo_file(given)
	assert.NoError(t, err)
	top, _ := actual.Top()
	assert.Equal(t, []SourceMap{{Source: SOURCE_WOWI, SourceID: "25324"}}, top.SourceMapList)
	assert.False(t, top.Legacy)
}

func Test_parse_nfo_file__legacy(t *testing.T) {
	for _, name := range []string{"curseforge.json", "tukui.json", "tukui-classic.json", "tukui-classic-tbc.json", "tukui-classic-wotlk.json"} {
		actual, err := parse_nfo_file(test_fixture_bytes("nfofiles/v7/" + name))
		assert.NoError(t, err, name)
		top, _ := actual.Top()
		assert.True(t, top.Legacy, name)
		assert.NotEmpty(t, top.GroupID, name)
	}
}

// a legacy object is written as a grouping-only object keeping its flags.
func Test_marshal_nfo_file__legacy_migrated(t *testing.T) {
	given, err := parse_nfo_file(test_fixture_bytes("nfofiles/v7/curseforge--ignored-pinned.json"))
	assert.NoError(t, err)

	b, err := marshal_nfo_file(nfo_file_stop_ignoring(given, true))
	assert.NoError(t, err)
	expected := `{"group-id":"https://www.curseforge.com/wow/addons/bequiet","primary?":true,"ignore?":false,"pinned-version":"9.0.2"}`
	assert.Equal(t, expected, string(b))

	actual, err := parse_nfo_file(b)
	assert.NoError(t, err)
	top, _ := actual.Top()
	assert.False(t, top.Legacy)
}

func Test_marshal_nfo_file__legacy_beneath_current(t *testing.T) {
	given, err := parse_nfo_file(test_fixture_bytes("nfofiles/v7/stack--curseforge-then-wowinterface.json"))
	assert.NoError(t, err)
	b, err := marshal_nfo_file(given)
	assert.NoError(t, err)
	assert.NotContains(t, string(b), "curseforge\"")
	assert.Contains(t, string(b), `"source":"wowinterface"`)
}

// what is accepted on read is written back without a validation error.
func FuzzParseNFOFile(f *testing.F) {
	entry_list, _ := os.ReadDir(v7_nfo_dir)
	for _, entry := range entry_list {
		b, _ := os.ReadFile(filepath.Join(v7_nfo_dir, entry.Name()))
		f.Add(b)
	}
	f.Add([]byte(`{"group-id": "x", "primary?": true}`))
	f.Add([]byte(`[{"group-id": "x"}, {"group-id": "y"}]`))
	f.Fuzz(func(t *testing.T, given []byte) {
		actual, err := parse_nfo_file(given)
		if err != nil {
			return
		}
		_, err = marshal_nfo_file(actual)
		assert.NoError(t, err)
	})
}

// --- loading

// writes `nfo_json` as the nfo file of the generated addon `dir_name` in `ad`.
func gen_addon_with_nfo(t *testing.T, ad AddonsDir, dir_name string, nfo_json []byte) {
	t.Helper()
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{dir_name}})
	assert.NoError(t, os.WriteFile(filepath.Join(ad.Path, dir_name, NFO_FILENAME), nfo_json, 0o644))
}

func Test_LoadAllInstalledAddons__legacy_host_ignored(t *testing.T) {
	ad := test_addons_dir(t)
	gen_addon_with_nfo(t, ad, "BeQuiet", test_fixture_bytes("nfofiles/v7/curseforge.json"))
	gen_addon_with_nfo(t, ad, "ElvUI", test_fixture_bytes("nfofiles/v7/tukui-classic-tbc.json"))
	gen_addon_with_nfo(t, ad, "AutoRepair", test_fixture_bytes("nfofiles/v7/stack--curseforge-then-wowinterface.json"))

	var actual []Addon
	log := capture_log(func() {
		var err error
		actual, err = LoadAllInstalledAddons(ad)
		assert.NoError(t, err)
		addons_dir_results(ad)
	})
	bequiet := addon_by_label(t, actual, "BeQuiet")
	assert.True(t, bequiet.IsIgnored)
	assert.Equal(t, "https://www.curseforge.com/wow/addons/bequiet", bequiet.NFO.GroupID, "grouped by its group ID")
	assert.Contains(t, addon_report(bequiet).IgnoredReason, "curseforge")
	assert.Contains(t, addon_report(addon_by_label(t, actual, "ElvUI")).IgnoredReason, "tukui-classic-tbc")

	autorepair := addon_by_label(t, actual, "AutoRepair")
	assert.False(t, autorepair.IsIgnored)
	assert.Equal(t, SOURCE_WOWI, autorepair.Source)

	assert.Contains(t, log, "level=DEBUG")
	assert.NotContains(t, log, "level=INFO")
	assert.Contains(t, log, "BeQuiet")
}

// a grouping-only nfo written when the user stopped ignoring a legacy addon is not
// ignored.
func Test_LoadAllInstalledAddons__legacy_explicitly_unignored(t *testing.T) {
	ad := test_addons_dir(t)
	gen_addon_with_nfo(t, ad, "BeQuiet", []byte(`{"group-id": "https://www.curseforge.com/wow/addons/bequiet", "primary?": true, "ignore?": false}`))
	actual, err := LoadAllInstalledAddons(ad)
	assert.NoError(t, err)
	assert.False(t, actual[0].IsIgnored)
}

func Test_LoadAllInstalledAddons__legacy_object_explicitly_unignored(t *testing.T) {
	ad := test_addons_dir(t)
	given := `{"installed-version": "9.0.2", "name": "bequiet", "group-id": "https://www.curseforge.com/wow/addons/bequiet",
		"primary?": true, "source": "curseforge", "source-id": 102609, "installed-game-track": "retail", "ignore?": false}`
	gen_addon_with_nfo(t, ad, "BeQuiet", []byte(given))
	actual, err := LoadAllInstalledAddons(ad)
	assert.NoError(t, err)
	assert.True(t, actual[0].InstalledAddonGroup[0].LegacyHost())
	assert.False(t, actual[0].IsIgnored)
}

// stopping ignoring a legacy addon writes a grouping-only nfo object.
func Test_StopIgnoringAddons__legacy(t *testing.T) {
	ad := test_addons_dir(t)
	gen_addon_with_nfo(t, ad, "BeQuiet", test_fixture_bytes("nfofiles/v7/curseforge.json"))
	installed, err := LoadAllInstalledAddons(ad)
	assert.NoError(t, err)
	assert.True(t, installed[0].InstalledAddonGroup[0].ImplicitlyIgnored())

	given := installed[0].InstalledAddonGroup[0]
	dir := filepath.Join(ad.Path, given.DirName)
	f, err := read_nfo_file(dir)
	assert.NoError(t, err)
	assert.NoError(t, write_nfo_file(dir, nfo_file_stop_ignoring(f, given.ImplicitlyIgnored())))

	actual, err := os.ReadFile(nfo_path(dir))
	assert.NoError(t, err)
	assert.Equal(t, `{"group-id":"https://www.curseforge.com/wow/addons/bequiet","primary?":true,"ignore?":false}`, string(actual))
}

func Test_LoadAllInstalledAddons__invalid_nfo_ignored(t *testing.T) {
	ad := test_addons_dir(t)
	gen_addon_with_nfo(t, ad, "EveryAddon", []byte(`{"installed-version": "1", "name": "everyaddon", "group-id": "x", "primary?": true,
		"source": "example", "source-id": "1", "installed-game-track": "retail"}`))

	var actual []Addon
	log := capture_log(func() {
		var err error
		actual, err = LoadAllInstalledAddons(ad)
		assert.NoError(t, err)
		addons_dir_results(ad)
	})
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, filepath.Join(ad.Path, "EveryAddon", NFO_FILENAME))
	assert.True(t, actual[0].IsIgnored)
	assert.Nil(t, actual[0].NFO)
	assert.Contains(t, addon_report(actual[0]).IgnoredReason, NFO_FILENAME)
	assert.FileExists(t, filepath.Join(ad.Path, "EveryAddon", NFO_FILENAME))
}

// a directory whose name is not valid UTF-8 is skipped, and left alone.
func Test_LoadAllInstalledAddons__invalid_dir_name(t *testing.T) {
	ad := test_addons_dir(t)
	given := "Every\xffAddon"
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{given}, Title: "EveryAddon"})
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{"Other\x07Addon"}, Title: "OtherAddon"})
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{"EveryOtherAddon"}})

	var actual []Addon
	log := capture_log(func() {
		var err error
		actual, err = LoadAllInstalledAddons(ad)
		assert.NoError(t, err)
		addons_dir_results(ad)
	})
	assert.Equal(t, []string{"EveryOtherAddon"}, addon_labels(actual))
	assert.Contains(t, log, "level=WARN")
	assert.Contains(t, log, core.About(ad.Path).String())
	assert.DirExists(t, filepath.Join(ad.Path, given))
}

// an install over an addon whose nfo file is invalid is refused, even from a zip the user
// chose, and the nfo file is left unchanged.
func Test_install__over_invalid_nfo_refused(t *testing.T) {
	given := []byte(`{"installed-version": "1", "name": "everyaddon", "group-id": "x", "primary?": true, "source": "example", "source-id": "1"}`)
	app, path, _ := app_with_installed(t, nil)
	gen_addon_with_nfo(t, MakeAddonsDir(path), "EveryAddon", given)

	err := InstallAddonFromZip(app, zip_of(t, test_addon_spec{DirList: []string{"EveryAddon"}}))
	assert.ErrorIs(t, err, ErrMetadataDamaged)
	assert.ErrorContains(t, err, "Fix metadata")
	assert.ErrorContains(t, err, "EveryAddon")
	actual, _ := os.ReadFile(filepath.Join(path, "EveryAddon", NFO_FILENAME))
	assert.Equal(t, string(given), string(actual))
}

// stopping ignoring an addon whose nfo file is invalid fails, saying how to repair it, and
// leaves the file unchanged.
func Test_StopIgnoringAddons__invalid_nfo_refused(t *testing.T) {
	given := []byte(`{}`)
	app, path, _ := app_with_installed(t, nil)
	gen_addon_with_nfo(t, MakeAddonsDir(path), "EveryAddon", given)
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))

	err := StopIgnoringAddons(app, []*core.Result{addon_result_by_label(t, app, "EveryAddon")})
	assert.ErrorIs(t, err, ErrMetadataDamaged)
	assert.ErrorContains(t, err, "Fix metadata")
	assert.ErrorContains(t, err, "EveryAddon")
	actual, _ := os.ReadFile(filepath.Join(path, "EveryAddon", NFO_FILENAME))
	assert.Equal(t, string(given), string(actual))
}

// an nfo file that is not JSON, or an empty object, is ignored with the reason.
func Test_LoadAllInstalledAddons__unreadable_nfo_ignored(t *testing.T) {
	for _, given := range []string{`{}`, `not json`, `{"Source": "github"}`} {
		ad := test_addons_dir(t)
		gen_addon_with_nfo(t, ad, "EveryAddon", []byte(given))
		actual, err := LoadAllInstalledAddons(ad)
		assert.NoError(t, err, given)
		assert.True(t, actual[0].IsIgnored, given)
		assert.Contains(t, addon_report(actual[0]).IgnoredReason, NFO_FILENAME, given)
	}
}

// an addon whose nfo file names an unknown source is ignored, so no request is made for it.
func Test_CheckForUpdates__unknown_source_not_requested(t *testing.T) {
	app, path, ft := app_with_installed(t, nil)
	gen_addon_with_nfo(t, MakeAddonsDir(path), "EveryAddon", []byte(`{"installed-version": "1", "name": "everyaddon", "group-id": "https://github.com/a/b",
		"primary?": true, "source": "example", "source-id": "a/b", "installed-game-track": "retail"}`))
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))

	CheckForUpdates(app)
	assert.Empty(t, ft.Requested())
}

// keys are compared exactly and may appear once, at every level.
func Test_parse_nfo_file__exact_keys(t *testing.T) {
	valid := `{"installed-version": "1", "name": "everyaddon", "group-id": "https://github.com/a/b", "primary?": true,
		"source": "github", "source-id": "a/b", "installed-game-track": "retail", "source-map-list": [{"source": "github", "source-id": "a/b"}]}`
	_, err := parse_nfo_file([]byte(valid))
	assert.NoError(t, err)

	for _, given := range []string{
		strings.Replace(valid, `"source": "github", "source-id"`, `"Source": "github", "source-id"`, 1),
		strings.Replace(valid, `"name": "everyaddon",`, `"name": "everyaddon", "name": "other",`, 1),
		strings.Replace(valid, `[{"source": "github"`, `[{"SOURCE": "github"`, 1),
		strings.Replace(valid, `[{"source": "github"`, `[{"source": "github", "source": "github"`, 1),
		"[" + strings.Replace(valid, `"group-id"`, `"Group-Id"`, 1) + "]",
	} {
		_, err := parse_nfo_file([]byte(given))
		assert.ErrorIs(t, err, ErrNFOInvalid, given)
	}
}
