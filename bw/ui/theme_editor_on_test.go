//go:build themeeditor

package ui

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
)

// with the `themeeditor` tag, the editor's script is embedded and unreleased builds offer it.
func Test_theme_editor__present(t *testing.T) {
	assert.True(t, THEME_EDITOR_BUILT_IN)
	_, err := fs.Stat(theme_editor_scripts(), "tcl-tk/theme-editor.tcl")
	assert.NoError(t, err)
	assert.Len(t, theme_editor_menu_items(), 2, "a separator and the 'Theme Editor' item")
}
