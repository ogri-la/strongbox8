package strongbox

import (
	"bw/core"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCombinedVersion(t *testing.T) {
	cases := []struct {
		given    Addon
		expected string
	}{
		{Addon{InstalledVersion: "1.2.3"}, "1.2.3"},
		{Addon{InstalledVersion: "1.2.3", AvailableVersion: "1.2.4", SourceUpdateList: []SourceUpdate{{Version: "1.2.4"}}, SourceUpdate: &SourceUpdate{Version: "1.2.4"}}, "1.2.4"},
		{Addon{InstalledVersion: "1.2.3", IsPinned: true, PinnedVersion: "1.2.3"}, "(pinned) 1.2.3"},
		{Addon{InstalledVersion: "1.2.3", IsIgnored: true}, "(ignored) 1.2.3"},
		{Addon{IsIgnored: true}, "(ignored)"},
		{Addon{InstalledVersion: "1.2.3", AvailableVersion: "1.2.4", IsIgnored: true}, "(ignored) 1.2.3"},
	}
	for _, c := range cases {
		actual := combined_version(c.given)
		assert.Equal(t, c.expected, actual)
	}
}

// every column the installed tab offers is a key in an addon's item map.
func TestInstalledColumnKeys(t *testing.T) {
	item_map := Addon{}.ItemMap()
	for _, key := range InstalledColumnKeys() {
		_, present := item_map[key]
		assert.True(t, present || key == core.COLUMN_STATUS, key)
	}
}

func TestSelectedColumnKeys(t *testing.T) {
	given := []string{"name", "tag-list", "dirsize", "uber-button", "browse-local", "bogus", "combined-version", "tags", "source"}
	expected := []string{"name", "tags", "size", "status", "combined-version", "source"}
	assert.Equal(t, expected, SelectedColumnKeys(given))
}

// the default columns are all shown.
func TestSelectedColumnKeys__default(t *testing.T) {
	assert.Len(t, SelectedColumnKeys(COL_LIST_DEFAULT), len(COL_LIST_DEFAULT))
}

// every column has a name in the settings that selects it again.
func Test_column_name(t *testing.T) {
	for _, key := range InstalledColumnKeys() {
		assert.Equal(t, []string{key}, SelectedColumnKeys([]string{column_name(key)}))
	}
	assert.Equal(t, "", column_name("bogus"))
}

// the fat preset is every column but the combined version.
func Test_COL_LIST_FAT(t *testing.T) {
	expected := slices.DeleteFunc(InstalledColumnKeys(), func(key string) bool { return key == "combined-version" })
	assert.Equal(t, expected, SelectedColumnKeys(COL_LIST_FAT))
	assert.Len(t, SelectedColumnKeys(COL_LIST_SKINNY), len(COL_LIST_SKINNY))
}

func Test_addon_status(t *testing.T) {
	update := func(a Addon) Addon {
		a.InstalledVersion, a.AvailableVersion = "1.2.3", "1.3"
		a.SourceUpdateList, a.SourceUpdate = []SourceUpdate{{Version: "1.3"}}, &SourceUpdate{Version: "1.3"}
		return a
	}
	cases := []struct {
		label    string
		given    Addon
		expected []core.StatusMark
	}{
		{"nothing to say", Addon{InstalledVersion: "1.2.3"}, []core.StatusMark{}},
		{"update", update(Addon{}), []core.StatusMark{{Symbol: "↦", Text: "1.3 available"}}},
		{"pinned", Addon{IsPinned: true, PinnedVersion: "1.2.3"}, []core.StatusMark{{Symbol: "⚫", Text: "pinned to 1.2.3"}}},
		{"ignored, so not updateable", update(Addon{IsIgnored: true}), []core.StatusMark{{Symbol: "⚪", Text: "ignored"}}},
	}
	for _, c := range cases {
		actual, known := Status(core.Result{Item: c.given})
		assert.True(t, known, c.label)
		assert.Equal(t, c.expected, actual, c.label)
	}
	_, known := Status(core.Result{Item: AddonsDir{}})
	assert.False(t, known)
}

func Test_addon_star(t *testing.T) {
	assert.Equal(t, "", addon_star(Addon{}))
	assert.Equal(t, "☆", addon_star(Addon{CatalogueAddon: &CatalogueAddon{}}))
	assert.Equal(t, "★", addon_star(Addon{CatalogueAddon: &CatalogueAddon{starred: true}}))
}

func Test_dir_size(t *testing.T) {
	root := t.TempDir()
	test_write_tree(t, root, test_file_tree{
		"EveryAddon/a.lua":     strings.Repeat("a", 1000),
		"EveryAddon/sub/b.lua": strings.Repeat("b", 500),
		"elsewhere/c.lua":      strings.Repeat("c", 9000),
	})
	dir := filepath.Join(root, "EveryAddon")
	assert.NoError(t, os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(dir, "linked-dir")))
	assert.NoError(t, os.Symlink(filepath.Join(root, "elsewhere", "c.lua"), filepath.Join(dir, "linked.lua")))
	assert.Equal(t, int64(1500), dir_size(dir), "links are not followed")

	link := filepath.Join(root, "LinkedAddon")
	assert.NoError(t, os.Symlink(dir, link))
	assert.Equal(t, int64(1500), dir_size(link), "the addon directory may be a link")

	assert.Equal(t, int64(0), dir_size(filepath.Join(root, "missing")))

	if os.Geteuid() == 0 {
		return // root can read everything
	}
	unreadable := filepath.Join(dir, "sub")
	assert.NoError(t, os.Chmod(unreadable, 0o000))
	defer os.Chmod(unreadable, 0o755)
	assert.Equal(t, int64(1000), dir_size(dir), "what cannot be read is left out")
}

// a bundle's size is the size of all of its directories.
func Test_Addon__size(t *testing.T) {
	ad := test_addons_dir(t)
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{"EveryAddon", "EveryAddon-Bundled"}, Source: SOURCE_WOWI, SourceID: "1"})
	small, err := LoadAllInstalledAddons(ad)
	assert.NoError(t, err)
	test_write_tree(t, ad.Path, test_file_tree{
		"EveryAddon/a.lua":         strings.Repeat("a", 1<<20),
		"EveryAddon-Bundled/b.lua": strings.Repeat("b", 2<<20),
	})
	big, err := LoadAllInstalledAddons(ad)
	assert.NoError(t, err)
	assert.Len(t, big, 1)
	assert.Equal(t, small[0].Size+3<<20, big[0].Size)
	assert.Equal(t, "3 MiB", big[0].ItemMap()["size"])
	assert.Less(t, small[0].ItemSortMap()["size"], big[0].ItemSortMap()["size"])

	assert.Equal(t, "", Addon{}.ItemMap()["size"], "an addon not installed has no size")
	assert.Equal(t, "", Addon{}.ItemSortMap()["size"])
}

// the versions shown are those of the .toc in use, or all of them when none suits.
func Test_Addon__game_version(t *testing.T) {
	toc := func(interface_version string) string {
		return test_gen_toc("EveryAddon", "1.2.3", interface_version, nil)
	}
	cases := []struct {
		label    string
		given    test_file_tree
		expected string
	}{
		{"suits the game track", test_file_tree{"EveryAddon.toc": toc("110002")}, "11.0.2"},
		{"does not suit it", test_file_tree{"EveryAddon.toc": toc("11507")}, "1.15.7"},
		{"none of several suits it", test_file_tree{"EveryAddon_Vanilla.toc": toc("11507"), "EveryAddon_Mists.toc": toc("50500")}, "1.15.7, 5.5.0"},
		{"one of several suits it", test_file_tree{"EveryAddon_Vanilla.toc": toc("11507"), "EveryAddon_Mainline.toc": toc("110002")}, "11.0.2"},
		{"not valid", test_file_tree{"EveryAddon.toc": toc("00000")}, ""},
	}
	for _, c := range cases {
		ad := test_addons_dir(t)
		ad.GameTrackID = GAMETRACK_RETAIL
		ad.Strict = true
		test_write_tree(t, filepath.Join(ad.Path, "EveryAddon"), c.given)
		addon_list, err := LoadAllInstalledAddons(ad)
		assert.NoError(t, err, c.label)
		if assert.Len(t, addon_list, 1, c.label) {
			assert.Equal(t, c.expected, addon_list[0].GameVersion, c.label)
		}
	}
}

func Test_CatalogueAddon__sort_values(t *testing.T) {
	given := []CatalogueAddon{
		{Label: "c", DownloadCount: 11816, UpdatedDate: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		{Label: "a", DownloadCount: 23, UpdatedDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Label: "b", DownloadCount: 2824, UpdatedDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, key := range []string{"downloads", core.ITEM_FIELD_DATE_UPDATED} {
		slices.SortFunc(given, func(a, b CatalogueAddon) int { return cmp.Compare(a.ItemSortMap()[key], b.ItemSortMap()[key]) })
		actual := given[0].Label + given[1].Label + given[2].Label
		assert.Equal(t, "abc", actual, key)
		slices.Reverse(given)
	}
}

// loads an addons dir of 100 addons with 5,000 files between them:
//
//	go test -run ^$ -bench LoadAllInstalledAddons ./src
func Benchmark_LoadAllInstalledAddons(b *testing.B) {
	ad := MakeAddonsDir(b.TempDir())
	contents := []byte(strings.Repeat("x", 4096))
	for i := range 100 {
		name := fmt.Sprintf("Addon%03d", i)
		for j := range 49 {
			dir := filepath.Join(ad.Path, name, fmt.Sprintf("dir%d", j%5))
			if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.lua", j)), contents, 0o644)); err != nil {
				b.Fatal(err)
			}
		}
		toc := fmt.Sprintf("## Interface: 110002\n## Title: %s\n## Version: 1.0\n", name)
		if err := os.WriteFile(filepath.Join(ad.Path, name, name+".toc"), []byte(toc), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		if addon_list, err := LoadAllInstalledAddons(ad); err != nil || len(addon_list) != 100 {
			b.Fatal(len(addon_list), err)
		}
	}
}
