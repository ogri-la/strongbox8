package strongbox

import (
	"archive/zip"
	"bytes"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
)

func Test_inspect_zipfile__minimal(t *testing.T) {
	expected := ZipReport{
		Contents: []string{
			"EveryAddon/",
			"EveryAddon/EveryAddon.lua",
			"EveryAddon/EveryAddon.toc",
		},
		TopLevelDirs: mapset.NewSet(
			"EveryAddon",
		),
		TopLevelFiles:         mapset.NewSet[string](),
		UnsafeEntries:         []string{},
		InvalidNames:          []string{},
		CaseCollisions:        []string{},
		EntryCount:            3,
		CompressedSizeBytes:   188,
		DecompressedSizeBytes: 289,
	}

	actual, err := inspect_zipfile(test_fixture_everyaddon_minimal_zip)
	assert.Nil(t, err)
	assert.Equal(t, expected, actual)
}

func Test_unzip_file(t *testing.T) {
	tmp := t.TempDir()
	expected := []string{
		"EveryAddon/",
		"EveryAddon/EveryAddon.lua",
		"EveryAddon/EveryAddon.toc",
	}
	actual, err := unzip_file(test_fixture_everyaddon_minimal_zip, tmp)
	assert.Nil(t, err)
	assert.Equal(t, expected, actual)

	assert.DirExists(t, filepath.Join(tmp, "EveryAddon/"))
	assert.FileExists(t, filepath.Join(tmp, "EveryAddon/EveryAddon.lua"))
	assert.FileExists(t, filepath.Join(tmp, "EveryAddon/EveryAddon.toc"))
}

// --- portable, bounded entry lists

// returns entries for the file paths in `name_list`, each declaring `size` bytes.
func entries(size uint64, name_list ...string) []zip_entry {
	out := []zip_entry{}
	for _, name := range name_list {
		out = append(out, zip_entry{Name: name, UncompressedSize: size, IsDir: strings.HasSuffix(name, "/")})
	}
	return out
}

// returns the error `valid_addon_zip_file` gives for an addon holding `extra` beside its
// `.toc` file.
func entry_list_error(extra ...zip_entry) error {
	return valid_addon_zip_file(zip_report(append(entries(10, "EveryAddon/EveryAddon.toc"), extra...)))
}

func Test_zip_report__portable_names(t *testing.T) {
	cases := []struct {
		given    string
		expected string // "" when allowed
	}{
		{"EveryAddon/EveryAddon.lua", ""},
		{"EveryAddon/Media/Ünïcödé.tga", ""},
		{"EveryAddon/Libs/LibStub-1.0/LibStub.lua", ""},
		{"EveryAddon/con.lua", "reserved"},
		{"EveryAddon/CON", "reserved"},
		{"EveryAddon/Con.tar.gz", "reserved"},
		{"EveryAddon/con .lua", "reserved"},
		{"EveryAddon/nul/x.lua", "reserved"},
		{"EveryAddon/aux.lua", "reserved"},
		{"EveryAddon/prn.txt", "reserved"},
		{"EveryAddon/com1.lua", "reserved"},
		{"EveryAddon/LPT9.lua", "reserved"},
		{"EveryAddon/com¹.lua", "reserved"},
		{"EveryAddon/conin$.lua", "reserved"},
		{"EveryAddon/conout$", "reserved"},
		{"EveryAddon/com0.lua", ""},
		{"EveryAddon/console.lua", ""},
		{"EveryAddon/icon.lua", ""},
		{"EveryAddon/x.lua.", "ends in a dot or a space"},
		{"EveryAddon/x.lua ", "ends in a dot or a space"},
		{"EveryAddon/Media./x.tga", "ends in a dot or a space"},
		{"EveryAddon/./x.lua", "ends in a dot or a space"},
		{"EveryAddon//x.lua", "empty"},
		{"EveryAddon/\xff.lua", "UTF-8"},
		{"EveryAddon/\x01.lua", "control"},
		{"EveryAddon/a\u0085.lua", "control"},
		{"EveryAddon/a\x7f.lua", "control"},
		{"EveryAddon/EveryAddon.lua:hidden", "not allowed"},
		{"EveryAddon/a<b.lua", "not allowed"},
		{"EveryAddon/a>b.lua", "not allowed"},
		{"EveryAddon/a\"b.lua", "not allowed"},
		{"EveryAddon/a|b.lua", "not allowed"},
		{"EveryAddon/a?b.lua", "not allowed"},
		{"EveryAddon/a*b.lua", "not allowed"},
		{"EveryAddon/" + strings.Repeat("a", 255), ""},
		{"EveryAddon/" + strings.Repeat("a", 256), "longer than"},
		{"EveryAddon/" + strings.Repeat("é", 128), "longer than"}, // 256 bytes
		{"EveryAddon" + strings.Repeat("/a", 31), ""},
		{"EveryAddon" + strings.Repeat("/a", 32), "deeper than"},
	}
	for _, c := range cases {
		actual := entry_list_error(entries(10, c.given)...)
		if c.expected == "" {
			assert.NoError(t, actual, c.given)
			continue
		}
		assert.ErrorContains(t, actual, "names that are not portable", c.given)
		assert.ErrorContains(t, actual, c.expected, c.given)
	}
}

func Test_zip_report__case_collisions(t *testing.T) {
	cases := []struct {
		given    []string
		expected string // "" when allowed
	}{
		{[]string{"EveryAddon/Media/a.tga", "EveryAddon/media/a.tga"}, "EveryAddon/Media, EveryAddon/media"},
		{[]string{"EveryAddon/Media/a.tga", "EveryAddon/media/b.tga"}, "EveryAddon/Media, EveryAddon/media"},
		{[]string{"EveryAddon/a.lua", "EveryAddon/A.lua"}, "EveryAddon/A.lua, EveryAddon/a.lua"},
		{[]string{"EveryAddon/Straße.lua", "EveryAddon/STRASSE.lua"}, ""}, // no simple case mapping between them
		{[]string{"EveryAddon/Media/", "EveryAddon/Media/a.tga"}, ""},
		{[]string{"EveryAddon/a.lua", "EveryAddon/b.lua"}, ""},
	}
	for _, c := range cases {
		actual := entry_list_error(entries(10, c.given...)...)
		if c.expected == "" {
			assert.NoError(t, actual, c.given)
			continue
		}
		assert.ErrorContains(t, actual, "paths that differ only by case: "+c.expected, c.given)
	}
	// the addon dir itself, against its .toc file's directory
	assert.ErrorContains(t, entry_list_error(entries(10, "everyaddon/x.lua")...), "differ only by case")
}

func Test_zip_report__declared_size(t *testing.T) {
	assert.NoError(t, entry_list_error(entries(uint64(MAX_ZIP_UNPACKED_BYTES)-10, "EveryAddon/big.bin")...))
	actual := entry_list_error(entries(uint64(MAX_ZIP_UNPACKED_BYTES)-9, "EveryAddon/big.bin")...)
	assert.ErrorContains(t, actual, "more than the 1 GiB strongbox allows")

	// 2 GiB declared over two entries, and sizes that would overflow a sum
	assert.ErrorContains(t, entry_list_error(entries(1<<30, "EveryAddon/a.bin", "EveryAddon/b.bin")...), "1 GiB")
	assert.ErrorContains(t, entry_list_error(entries(math.MaxUint64, "EveryAddon/a.bin", "EveryAddon/b.bin")...), "1 GiB")
}

func Test_zip_report__entry_count(t *testing.T) {
	name_list := []string{}
	for i := range MAX_ZIP_ENTRIES - 1 {
		name_list = append(name_list, fmt.Sprintf("EveryAddon/%d.lua", i))
	}
	assert.NoError(t, entry_list_error(entries(1, name_list...)...))
	actual := entry_list_error(entries(1, append(name_list, "EveryAddon/one-more.lua")...)...)
	assert.ErrorContains(t, actual, "50001 entries, more than the 50000 strongbox allows")
}

// every reserved device name is refused, in any case, and the error names the entry.
func Test_zip_report__every_reserved_name(t *testing.T) {
	base_list := []string{"CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$"}
	for _, digit := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
		base_list = append(base_list, "COM"+digit, "LPT"+digit)
	}
	for _, base := range base_list {
		title := base[:1] + strings.ToLower(base[1:])
		for _, given := range []string{base, strings.ToLower(base), title, base + ".lua", title + ".lua", strings.ToLower(base) + " .tar.gz"} {
			name := "EveryAddon/" + given
			actual := entry_list_error(entries(10, name)...)
			assert.ErrorContains(t, actual, "reserved", name)
			assert.ErrorContains(t, actual, name, name)
		}
	}
}

// at most three offending names are listed.
func Test_zip_report__three_names(t *testing.T) {
	actual := entry_list_error(entries(1, "EveryAddon/con.lua", "EveryAddon/nul.lua", "EveryAddon/aux.lua", "EveryAddon/prn.lua")...)
	assert.ErrorContains(t, actual, ", ...")
	assert.Equal(t, 3, strings.Count(actual.Error(), "reserved"))
}

// returns the path to a zip of EveryAddon whose `EveryAddon/big.bin` unpacks to more than
// it declares, so its extraction fails.
func lying_zip(t *testing.T) string {
	t.Helper()
	zip_path := filepath.Join(t.TempDir(), "lying.zip")
	fh, err := os.Create(zip_path)
	assert.NoError(t, err)
	zw := zip.NewWriter(fh)
	toc, _ := zw.Create("EveryAddon/EveryAddon.toc")
	toc.Write([]byte("## Title: EveryAddon\n"))
	body := bytes.Repeat([]byte("x"), 1000)
	w, err := zw.CreateRaw(&zip.FileHeader{
		Name:               "EveryAddon/big.bin",
		Method:             zip.Store,
		CRC32:              crc32.ChecksumIEEE(body),
		CompressedSize64:   uint64(len(body)),
		UncompressedSize64: 10,
	})
	assert.NoError(t, err)
	w.Write(body)
	assert.NoError(t, zw.Close())
	fh.Close()
	return zip_path
}

// `archive/zip` stops an entry that unpacks to more than it declares, which makes the
// declared size a real limit.
func Test_unzip_file__entry_larger_than_declared(t *testing.T) {
	zip_path := lying_zip(t)

	report, err := inspect_zipfile(zip_path)
	assert.NoError(t, err)
	assert.NoError(t, valid_addon_zip_file(report), "the declared sizes are within limits")

	dest := t.TempDir()
	_, err = unzip_file(zip_path, dest)
	assert.Error(t, err)
	actual, _ := os.ReadFile(filepath.Join(dest, "EveryAddon", "big.bin"))
	assert.LessOrEqual(t, len(actual), 10)
}

// every name the checks accept stays inside the addons dir when joined to it, and holds
// none of the refused characters or names.
func FuzzZipEntryName(f *testing.F) {
	for _, seed := range []string{
		"EveryAddon/EveryAddon.lua", "EveryAddon/../x", "EveryAddon/con.lua", "EveryAddon\\x.lua", "/x", "C:/x",
		"EveryAddon/a:b", "./EveryAddon/x", "EveryAddon/x.", "EveryAddon/\xff", "EveryAddon//x", "..", "a/./b",
	} {
		f.Add(seed)
	}
	addons_dir := filepath.FromSlash("/addons")
	f.Fuzz(func(t *testing.T, given string) {
		report := zip_report([]zip_entry{{Name: given}})
		if len(report.UnsafeEntries) > 0 || len(report.InvalidNames) > 0 {
			return
		}
		name := normalise_entry_name(given)
		joined := filepath.Join(addons_dir, filepath.FromSlash(name))
		if !strings.HasPrefix(joined, addons_dir+string(filepath.Separator)) {
			t.Fatalf("%q leaves the addons dir: %q", given, joined)
		}
		if !utf8.ValidString(name) || strings.ContainsAny(name, "<>:\"|?*\\") {
			t.Fatalf("%q holds a refused character", given)
		}
		for _, seg := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
			if seg == "" || seg == "." || seg == ".." || reserved_device_name(seg) || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
				t.Fatalf("%q holds a refused segment %q", given, seg)
			}
			for _, r := range seg {
				if unicode.IsControl(r) {
					t.Fatalf("%q holds a control character", given)
				}
			}
		}
	})
}
