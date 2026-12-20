//go:build unix

package strongbox

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

// writes a zip to `zip_path` holding `entry_list`, each entry with its recorded mode.
func test_write_zip_modes(t *testing.T, zip_path string, entry_list []struct {
	name string
	mode fs.FileMode
}) {
	t.Helper()
	fh, err := os.Create(zip_path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	zw := zip.NewWriter(fh)
	for _, e := range entry_list {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if !e.mode.IsDir() {
			w.Write([]byte("x"))
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// returns the mode bits of `path`.
func perm(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func Test_unzip_file__fixed_modes(t *testing.T) {
	prev := syscall.Umask(0o077)
	defer syscall.Umask(prev)

	zip_path := filepath.Join(t.TempDir(), "modes.zip")
	test_write_zip_modes(t, zip_path, []struct {
		name string
		mode fs.FileMode
	}{
		{"EveryAddon/", fs.ModeDir | 0o700},
		{"EveryAddon/EveryAddon.toc", 0o600},
		{"EveryAddon/run.sh", 0o777},
		{"EveryAddon/Libs/x.lua", 0o4755},
	})
	dest := t.TempDir()
	os.MkdirAll(filepath.Join(dest, "EveryAddon"), 0o700)
	os.WriteFile(filepath.Join(dest, "EveryAddon", "EveryAddon.toc"), []byte("old"), 0o600)

	_, err := unzip_file(zip_path, dest)
	assert.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o755), perm(t, filepath.Join(dest, "EveryAddon")))
	assert.Equal(t, fs.FileMode(0o755), perm(t, filepath.Join(dest, "EveryAddon", "Libs")), "a directory only implied by a file")
	assert.Equal(t, fs.FileMode(0o644), perm(t, filepath.Join(dest, "EveryAddon", "EveryAddon.toc")), "an existing file")
	assert.Equal(t, fs.FileMode(0o644), perm(t, filepath.Join(dest, "EveryAddon", "run.sh")))
	info, _ := os.Stat(filepath.Join(dest, "EveryAddon", "Libs", "x.lua"))
	assert.Equal(t, fs.FileMode(0o644), info.Mode()&(fs.ModePerm|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky))
}

// a symbolic link already in the addons dir is never followed, wherever it points.
func Test_unzip_file__existing_symlink(t *testing.T) {
	cases := []struct {
		name   string
		link   string // path of the link inside the addons dir
		target func(addons_dir, outside string) string
		entry  string
	}{
		{"top level, outside", "EveryAddon", func(_, outside string) string { return outside }, "EveryAddon/EveryAddon.toc"},
		{"top level, inside", "EveryAddon", func(addons_dir, _ string) string { return filepath.Join(addons_dir, "Other") }, "EveryAddon/EveryAddon.toc"},
		{"nested, outside", "EveryAddon/Media", func(_, outside string) string { return outside }, "EveryAddon/Media/a.tga"},
		{"nested, to another addon", "EveryAddon/Media", func(addons_dir, _ string) string { return filepath.Join(addons_dir, "Other") }, "EveryAddon/Media/a.tga"},
		{"file, outside", "EveryAddon/EveryAddon.toc", func(_, outside string) string { return filepath.Join(outside, "x") }, "EveryAddon/EveryAddon.toc"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			addons_dir := t.TempDir()
			outside := t.TempDir()
			os.MkdirAll(filepath.Join(addons_dir, "Other"), 0o755)
			os.MkdirAll(filepath.Dir(filepath.Join(addons_dir, c.link)), 0o755)
			assert.NoError(t, os.Symlink(c.target(addons_dir, outside), filepath.Join(addons_dir, c.link)))
			zip_path := filepath.Join(t.TempDir(), "x.zip")
			test_write_zip(t, zip_path, test_file_tree{c.entry: "x"})

			_, err := unzip_file(zip_path, addons_dir)
			assert.ErrorContains(t, err, "symbolic link")
			assert.Empty(t, test_dir_contents(t, outside))
			assert.Empty(t, test_dir_contents(t, filepath.Join(addons_dir, "Other")))
		})
	}
}

// an install over a top-level directory that is a symbolic link is refused before
// anything is removed or written.
func Test_install_zip__symlinked_addon_dir(t *testing.T) {
	ad := test_addons_dir(t)
	outside := t.TempDir()
	test_gen_addon(t, outside, test_addon_spec{DirList: []string{"EveryAddon"}, Version: "0.1"})
	assert.NoError(t, os.Symlink(filepath.Join(outside, "EveryAddon"), filepath.Join(ad.Path, "EveryAddon")))
	before := test_dir_contents(t, filepath.Join(outside, "EveryAddon"))

	err := install_spec(t, ad, test_addon_spec{DirList: []string{"EveryAddon"}}, InstallOpts{})
	assert.ErrorContains(t, err, "symbolic link")
	assert.Equal(t, before, test_dir_contents(t, filepath.Join(outside, "EveryAddon")))
	info, err := os.Lstat(filepath.Join(ad.Path, "EveryAddon"))
	assert.NoError(t, err)
	assert.NotZero(t, info.Mode()&fs.ModeSymlink, "the link is kept")
}

// a link anywhere the zip would write is found before the previous version is removed.
func Test_install_zip__nested_link_refused_before_removal(t *testing.T) {
	ad := test_addons_dir(t)
	outside := filepath.Join(t.TempDir(), "outside.lua")
	os.WriteFile(outside, []byte("outside"), 0o644)
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{"EveryAddon"}, Version: "0.1"})
	os.MkdirAll(filepath.Join(ad.Path, "Shared"), 0o755)
	assert.NoError(t, os.Symlink(outside, filepath.Join(ad.Path, "Shared", "Shared.lua")))
	toc_path := filepath.Join(ad.Path, "EveryAddon", "EveryAddon.toc")
	before, _ := os.ReadFile(toc_path)

	err := install_spec(t, ad, test_addon_spec{DirList: []string{"EveryAddon", "Shared"}}, InstallOpts{})
	assert.ErrorContains(t, err, "symbolic link")
	assert.ErrorContains(t, err, "Shared/Shared.lua")
	actual_toc, _ := os.ReadFile(toc_path)
	assert.Equal(t, string(before), string(actual_toc), "the previous version is kept")
	actual, _ := os.ReadFile(outside)
	assert.Equal(t, "outside", string(actual))
}

// a file where the zip needs a directory is found before anything is removed.
func Test_install_zip__file_in_the_way_refused_before_removal(t *testing.T) {
	ad := test_addons_dir(t)
	test_gen_addon(t, ad.Path, test_addon_spec{DirList: []string{"EveryAddon"}, Version: "0.1"})
	os.WriteFile(filepath.Join(ad.Path, "Shared"), []byte("x"), 0o644)
	toc_path := filepath.Join(ad.Path, "EveryAddon", "EveryAddon.toc")
	before, _ := os.ReadFile(toc_path)

	err := install_spec(t, ad, test_addon_spec{DirList: []string{"EveryAddon", "Shared"}}, InstallOpts{})
	assert.ErrorContains(t, err, "not a directory")
	actual_toc, _ := os.ReadFile(toc_path)
	assert.Equal(t, string(before), string(actual_toc), "the previous version is kept")
}

// an existing file is replaced, not written through: another name for the same file is
// left as it was.
func Test_unzip_file__hard_link_not_written_through(t *testing.T) {
	addons_dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.lua")
	os.WriteFile(outside, []byte("outside"), 0o600)
	os.MkdirAll(filepath.Join(addons_dir, "EveryAddon"), 0o755)
	if err := os.Link(outside, filepath.Join(addons_dir, "EveryAddon", "EveryAddon.lua")); err != nil {
		t.Skip("hard links across these directories are not supported:", err)
	}
	zip_path := filepath.Join(t.TempDir(), "x.zip")
	test_write_zip(t, zip_path, test_file_tree{"EveryAddon/EveryAddon.lua": "new"})

	_, err := unzip_file(zip_path, addons_dir)
	assert.NoError(t, err)
	actual, _ := os.ReadFile(outside)
	assert.Equal(t, "outside", string(actual))
	assert.Equal(t, fs.FileMode(0o600), perm(t, outside))
	actual, _ = os.ReadFile(filepath.Join(addons_dir, "EveryAddon", "EveryAddon.lua"))
	assert.Equal(t, "new", string(actual))
}

// a link recorded in the zip is refused.
func Test_inspect_zipfile__link_entry(t *testing.T) {
	zip_path := filepath.Join(t.TempDir(), "link.zip")
	test_write_zip_modes(t, zip_path, []struct {
		name string
		mode fs.FileMode
	}{
		{"EveryAddon/EveryAddon.toc", 0o644},
		{"EveryAddon/escape", fs.ModeSymlink | 0o777},
	})
	report, err := inspect_zipfile(zip_path)
	assert.NoError(t, err)
	assert.ErrorContains(t, valid_addon_zip_file(report), "EveryAddon/escape")
	_, err = unzip_file(zip_path, t.TempDir())
	assert.Error(t, err)
}

// a directory shared with another addon is kept when its addon is removed, so a link
// inside it is found before anything is removed.
func Test_install_zip__link_in_shared_dir_refused_before_removal(t *testing.T) {
	ad := test_addons_dir(t)
	outside := t.TempDir()
	assert.NoError(t, install_spec(t, ad, test_addon_spec{DirList: []string{"Other", "Lib"}}, InstallOpts{}))
	assert.NoError(t, install_spec(t, ad, test_addon_spec{DirList: []string{"EveryAddon", "Lib"}}, InstallOpts{}))
	assert.True(t, read_nfo(t, ad, "Lib").IsMutualDependency())
	assert.NoError(t, os.Symlink(outside, filepath.Join(ad.Path, "Lib", "Media")))
	toc_path := filepath.Join(ad.Path, "EveryAddon", "EveryAddon.toc")
	before, _ := os.ReadFile(toc_path)

	given := test_addon_spec{DirList: []string{"EveryAddon", "Lib"}, Version: "2.0"}
	tree := test_addon_tree(given)
	tree["Lib/Media/a.tga"] = "x"
	zip_path := filepath.Join(t.TempDir(), "x.zip")
	test_write_zip(t, zip_path, tree)

	err := install_zip(ad, catalogue_target(ad, given), zip_path, InstallOpts{})
	assert.ErrorContains(t, err, "Lib/Media is a symbolic link")
	actual, _ := os.ReadFile(toc_path)
	assert.Equal(t, string(before), string(actual), "the previous version is kept")
	assert.Empty(t, test_dir_contents(t, outside))
}
