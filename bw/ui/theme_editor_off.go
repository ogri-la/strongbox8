//go:build !themeeditor

package ui

import (
	"bw/core"
	"io/fs"

	"github.com/visualfc/atk/tk"
)

// the theme editor is built only with the `themeeditor` build tag. See `theme_editor.go`.
const THEME_EDITOR_BUILT_IN = false

func theme_editor_scripts() fs.FS {
	return nil
}

func new_theme_editor_frame(_ *tk.Paned) *tk.Frame {
	return nil
}

func theme_editor_menu_items() []core.MenuItem {
	return nil
}

func (gui *GUIUI) configure_theme_editor() {}
