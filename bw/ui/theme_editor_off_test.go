//go:build !themeeditor

package ui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// without the `themeeditor` tag, nothing of the theme editor is built in.
func Test_theme_editor__absent(t *testing.T) {
	assert.False(t, THEME_EDITOR_BUILT_IN)
	assert.Nil(t, theme_editor_scripts())
	assert.Empty(t, theme_editor_menu_items())
}
