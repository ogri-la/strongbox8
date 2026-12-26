package strongbox

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/quick"
	"unicode/utf8"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
)

func Test_find_toc_files(t *testing.T) {
	path_list, err := find_toc_files(filepath.Join(test_fixture_everyaddon_maximal, "EveryAddon"))
	assert.Nil(t, err)
	expected := 5 // retail, vanilla, tbc, wrath, cata
	assert.Equal(t, expected, len(path_list))

	path_list2, err := find_toc_files(filepath.Join(test_fixture_everyaddon_maximal, "EveryAddon_Config"))
	assert.Nil(t, err)
	expected = 1 // toc with multiple interfaces
	assert.Equal(t, expected, len(path_list2))
}

func TestReadAddonTOCFile(t *testing.T) {
	fixture := filepath.Join(test_fixture_everyaddon_minimal, "EveryAddon", "EveryAddon.toc")
	expected := map[string]string{
		"author":         "John Doe",
		"defaultstate":   "enabled",
		"description":    "Does what no other addon does, slightly differently",
		"interface":      "70000",
		"savedvariables": "EveryAddon_Foo,EveryAddon_Bar",
		"title":          "EveryAddon 1.2.3",
		"version":        "1.2.3",
	}
	actual, err := ReadAddonTOCFile(fixture)
	assert.FileExists(t, fixture)
	assert.Nil(t, err)
	assert.Equal(t, expected, actual)
}

func TestParseTOCFile(t *testing.T) {
	fixture := filepath.Join(test_fixture_everyaddon_minimal, "EveryAddon", "EveryAddon.toc")
	expected := TOC{
		Name:                           "everyaddon",
		Label:                          "EveryAddon",
		Title:                          "EveryAddon 1.2.3",
		Notes:                          "Does what no other addon does, slightly differently",
		URL:                            "file://" + fixture,
		DirName:                        "EveryAddon",
		FileName:                       "EveryAddon.toc",
		InterfaceVersionSet:            mapset.NewSet(70000),
		InstalledVersion:               "1.2.3",
		SourceMapList:                  []SourceMap{},
		InterfaceVersionGameTrackIDSet: mapset.NewSet(GAMETRACK_RETAIL),
		FileNameGameTrackID:            "", // not able to guess
		GameTrackIDSet:                 mapset.NewSet(GAMETRACK_RETAIL),
	}
	actual, err := ParseTOCFile(fixture)
	assert.FileExists(t, fixture)
	assert.Nil(t, err)
	assert.Equal(t, expected, actual)
}

// a .toc's game tracks are the union of its interface versions' game tracks and the game
// track guessed from its file name.
// an invalid interface version contributes nothing.
func Test_coerce_toc_data__game_tracks(t *testing.T) {
	var cases = []struct {
		file_name         string
		interface_version string
		expected          mapset.Set[GameTrackID]
	}{
		{"EveryAddon.toc", "110002, 50500, 40400, 11503", mapset.NewSet(GAMETRACK_RETAIL, GAMETRACK_CLASSIC_MISTS, GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC)},
		{"EveryAddon.toc", "1234", mapset.NewSet[GameTrackID]()},
		{"EveryAddon.toc", "50500", mapset.NewSet(GAMETRACK_CLASSIC_MISTS)},
		{"EveryAddon.toc", "16000", mapset.NewSet(GAMETRACK_FOREVER)},
		{"EveryAddon_Cata.toc", "1234", mapset.NewSet(GAMETRACK_CLASSIC_CATA)},
		{"EveryAddon_Mists.toc", "1234", mapset.NewSet(GAMETRACK_CLASSIC_MISTS)},
		{"EveryAddon-Forever.toc", "1234", mapset.NewSet(GAMETRACK_FOREVER)},
		{"EveryAddon-Camelot.toc", "1234", mapset.NewSet(GAMETRACK_FOREVER)},
		{"EveryAddon-WOTLKC.toc", "1234", mapset.NewSet(GAMETRACK_CLASSIC_WOTLK)},
		{"EveryAddon.toc", "1234, 110002", mapset.NewSet(GAMETRACK_RETAIL)},
	}
	for _, c := range cases {
		given := map[string]string{"title": "EveryAddon", "interface": c.interface_version}
		actual := coerce_toc_data(given, filepath.Join("/path/to/EveryAddon", c.file_name))
		assert.Equal(t, c.expected, actual.GameTrackIDSet, c.file_name+" "+c.interface_version)
		assert.False(t, actual.InterfaceVersionGameTrackIDSet.Contains(""), c.interface_version)
	}
}

// property: whatever its interface versions and file name, a .toc's game tracks are all
// supported game tracks.
func Test_coerce_toc_data__property(t *testing.T) {
	suffix_list := []string{"", "_Mainline", "_Vanilla", "_Classic", "_TBC", "_BCC", "_Wrath", "_Cata", "_Mists", "_Forever", "_Standard", "_Config"}
	supported := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		interface_list := []string{}
		for range r.Intn(5) {
			// covers invalid versions either side of the valid range, and non-numbers.
			interface_list = append(interface_list, random_pick(r, []string{
				fmt.Sprint(r.Intn(1100000)), fmt.Sprint(-r.Intn(100)), "foo", "",
			}))
		}
		kvs := map[string]string{"title": "EveryAddon", "interface": strings.Join(interface_list, ", ")}
		file_name := "EveryAddon" + random_pick(r, suffix_list) + ".toc"
		toc := coerce_toc_data(kvs, filepath.Join("/path/to/EveryAddon", file_name))
		for game_track := range toc.GameTrackIDSet.Iter() {
			if !SUPPORTED_GAME_TRACKS.Contains(game_track) {
				return false
			}
		}
		return true
	}
	assert.Nil(t, quick.Check(supported, &quick.Config{MaxCount: 2000}))
}

// a .toc written in another encoding is read with the replacement character in place of
// each invalid byte.
func Test_ParseTOCFile__invalid_utf8(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "EveryAddon")
	assert.NoError(t, os.Mkdir(dir, 0o755))
	path := filepath.Join(dir, "EveryAddon.toc")
	assert.NoError(t, os.WriteFile(path, []byte("## Interface: 110000\n## Title: Every\xffAddon\n## Notes: caf\xe9\n"), 0o644))

	actual, err := ParseTOCFile(path)
	assert.NoError(t, err)
	assert.Equal(t, "caf�", actual.Notes)
	assert.Equal(t, "Every�Addon", actual.Label)
}

// a WoWInterface ID that fails its grammar is not a source.
func Test_coerce_toc_data__x_wowi_id_grammar(t *testing.T) {
	for _, given := range []string{"0", "0123", "12345678901"} {
		actual := coerce_toc_data(map[string]string{"x-wowi-id": given}, "/EveryAddon/EveryAddon.toc")
		assert.Empty(t, actual.SourceMapList, given)
	}
}

// a GitHub URL whose decoded path fails the source ID grammar is not a source.
func Test_coerce_toc_data__github_url_grammar(t *testing.T) {
	for _, key := range []string{"x-github", "x-website"} {
		for _, given := range []string{
			"https://github.com/owner/repo%3Fx=1",
			"https://github.com/owner%3F/repo",
			"https://github.com/owner/..",
			"https://github.com/owner/%2E%2E",
			"https://github.com/owner",
		} {
			actual := coerce_toc_data(map[string]string{key: given}, "/EveryAddon/EveryAddon.toc")
			assert.Empty(t, actual.SourceMapList, key+" "+given)
		}
	}
}

// every source a .toc names meets its source ID grammar, whatever its values.
func FuzzCoerceTocData(f *testing.F) {
	f.Add("https://github.com/owner/repo", "https://github.com/owner/repo%3Fx=1", "12345")
	f.Add("https://github.com/a/b/tree/main", "https://www.github.com/a/%2E%2E", "0")
	f.Fuzz(func(t *testing.T, x_github string, x_website string, x_wowi_id string) {
		kvs := map[string]string{"x-github": x_github, "x-website": x_website, "x-wowi-id": x_wowi_id}
		for _, sm := range coerce_toc_data(kvs, "/EveryAddon/EveryAddon.toc").SourceMapList {
			assert.NoError(t, valid_source_id(sm.Source, string(sm.SourceID)), "%v", kvs)
		}
	})
}

// every value read from a .toc is valid UTF-8, whatever bytes the file holds.
func FuzzParseTOCFile(f *testing.F) {
	f.Add("## Interface: 110000\n## Title: EveryAddon\n## Notes: caf\xe9\n")
	f.Add("# ## Title: x\n## X-Github: https://github.com/a/b\n")
	f.Fuzz(func(t *testing.T, given string) {
		for key, val := range parse_toc_file(given) {
			assert.True(t, utf8.ValidString(key), "%q", key)
			assert.True(t, utf8.ValidString(val), "%q", val)
		}
	})
}
