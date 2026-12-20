package ui

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// the scripts installed for every build hold only what the application loads at runtime.
func Test_tcltk_fs__runtime_scripts_only(t *testing.T) {
	for _, path := range []string{"tcl-tk/tablelist7.6", "tcl-tk/tablelist-patches", "tcl-tk/ttk-themes"} {
		_, err := fs.Stat(TCLTK_FS, path)
		assert.NoError(t, err, path)
	}
	for _, path := range []string{"tcl-tk/theme-editor.tcl", "tcl-tk/tests", "tcl-tk/tablelist7.6/demos", "tcl-tk/tablelist7.6/doc"} {
		_, err := fs.Stat(TCLTK_FS, path)
		assert.ErrorIs(t, err, fs.ErrNotExist, path)
	}
}

// the scripts written to the data directory leave out the theme editor and the tests.
func Test_install_scripts__runtime_scripts_only(t *testing.T) {
	dst := t.TempDir()
	tcltk_dir, err := install_scripts(TCLTK_FS, dst)
	require.NoError(t, err)
	assert.DirExists(t, filepath.Join(tcltk_dir, "tablelist7.6"))
	assert.NoFileExists(t, filepath.Join(tcltk_dir, "theme-editor.tcl"))
	assert.NoDirExists(t, filepath.Join(tcltk_dir, "tests"))
}

// release builds never ask for the theme editor.
func Test_release_build__no_theme_editor(t *testing.T) {
	given, err := os.ReadFile(filepath.Join("..", "..", "release.sh"))
	require.NoError(t, err)
	require.Contains(t, string(given), "go build", "release.sh no longer builds with `go build`; update this test")
	assert.NotContains(t, string(given), "themeeditor")
	assert.False(t, strings.Contains(string(given), "-tags"), "release.sh passes build tags; check none of them is `themeeditor`")
}
