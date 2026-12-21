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

// returns the `go build` command in the shell script `script`, with its continuation lines.
func go_build_command(script string) string {
	_, after, found := strings.Cut(script, "go build")
	if !found {
		return ""
	}
	command := "go build"
	for line := range strings.Lines(after) {
		command += line
		if !strings.HasSuffix(strings.TrimRight(line, " \t\n"), "\\") {
			break
		}
	}
	return command
}

// release builds never ask for the theme editor, and check each binary for it.
func Test_release_build__no_theme_editor(t *testing.T) {
	given, err := os.ReadFile(filepath.Join("..", "..", "release.sh"))
	require.NoError(t, err)
	actual := go_build_command(string(given))
	require.NotEmpty(t, actual, "release.sh no longer builds with `go build`; update this test")
	assert.Contains(t, actual, "-o ", "the whole `go build` command is read")
	assert.NotContains(t, actual, "themeeditor")
	assert.False(t, strings.Contains(actual, "-tags"), "release.sh passes build tags; check none of them is `themeeditor`")
	assert.Contains(t, string(given), `check_no_theme_editor "strongbox/$output_path"`, "each release binary is checked")
}
