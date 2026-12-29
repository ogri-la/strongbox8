//go:build themeeditor

package ui

import (
	"bw/core"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/visualfc/atk/tk"
)

// the theme editor is a development tool: it evaluates Tcl and writes the theme's source files.
// it is built only with the `themeeditor` build tag, so release builds do not contain it.
const THEME_EDITOR_BUILT_IN = true

//go:embed tcl-tk/theme-editor.tcl
var theme_editor_fs embed.FS

// returns the theme editor's embedded script.
func theme_editor_scripts() fs.FS {
	return theme_editor_fs
}

// returns the frame the theme editor is shown in, beside the main content in `paned`.
func new_theme_editor_frame(paned *tk.Paned) *tk.Frame {
	return tk.NewFrame(paned)
}

// returns the menu items that show and hide the theme editor in unreleased builds.
func theme_editor_menu_items() []core.MenuItem {
	if !core.Debug() {
		return nil
	}
	return []core.MenuItem{
		core.MENU_SEP,
		{Name: "Theme Editor", Fn: func(app *core.App) {
			// unsafe: the script is a constant.
			_, err := tk.MainInterp().UnsafeEvalAsString(`theme_editor::toggle_embedded_editor`)
			if err != nil {
				slog.Error("failed to toggle theme editor", "error", err)
			}
		}},
	}
}

// loads the theme editor from the binary and creates it, hidden, in the main window's
// theme editor frame. It saves theme changes into the repository above the working directory.
// panics when the editor cannot be loaded.
// must be called on the Tk thread.
func (gui *GUIUI) configure_theme_editor() {
	slog.Debug("configuring embedded theme editor")

	// the app is essentially split into two areas, the 'main content' and the 'theme editor'.
	// this is the path to where we display the theme editor.
	parent_path := gui.mw.theme_editor_frame.Id()

	theme_editor_content, err := theme_editor_fs.ReadFile("tcl-tk/theme-editor.tcl")
	if err != nil {
		slog.Error("cannot find theme editor", "error", err)
		panic("programming error")
	}

	// unsafe: the script is the theme editor, embedded in the binary.
	_, err = tk.MainInterp().UnsafeEvalAsString(string(theme_editor_content))
	if err != nil {
		slog.Error("failed to source theme editor", "error", err)
		panic("programming error")
	}

	// create the editor and tell it who it's parent is
	// pass the repository path so theme editor can save to source files
	cwd, err := os.Getwd()
	if err != nil {
		slog.Error("failed to get working directory", "error", err)
		panic(err)
	}
	// Go up one level from ./strongbox to repository root (./strongbox2)
	repo_path := filepath.Dir(cwd)

	tcl_command := fmt.Sprintf(`
		if {[namespace exists theme_editor]} {
			if {[info commands theme_editor::create_embedded_editor] ne ""} {
				set ::theme_editor::tcl_source_dir %s
				theme_editor::create_embedded_editor %s
			} else {
				puts "ERROR: create_embedded_editor command not found"
				exit 1
			}
		} else {
			puts "ERROR: theme_editor namespace not found"
			exit 1
		}
	`, tk.Quote(repo_path), parent_path)

	// unsafe: the script holds a quoted path and a widget id.
	result, err := tk.MainInterp().UnsafeEvalAsString(tcl_command)
	if err != nil {
		slog.Error("failed to launch embedded theme editor", "error", err, "result", result)
		panic("programming error")
	}
}
