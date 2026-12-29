package ui

import (
	"bw/core"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/visualfc/atk/tk"
)

// what a colour of a theme is for.
type colour_name string

const (
	colour_window      colour_name = "window"
	colour_text        colour_name = "text"
	colour_disabled    colour_name = "disabled" // text of what cannot be used
	colour_field       colour_name = "field"    // text boxes, and what progress bars fill
	colour_border      colour_name = "border"
	colour_divider     colour_name = "divider" // between a table and the side panel
	colour_focus       colour_name = "focus"   // the border of what has the keyboard
	colour_raised      colour_name = "raised"  // buttons and the tab in front
	colour_hover       colour_name = "hover"   // a button under the pointer
	colour_select      colour_name = "select"  // text selected in a text box
	colour_select_text colour_name = "select-text"
	colour_progress    colour_name = "progress"
	colour_link        colour_name = "link"

	colour_table         colour_name = "table"
	colour_table_text    colour_name = "table-text"
	colour_table_stripe  colour_name = "table-stripe" // every other row
	colour_table_select  colour_name = "table-select"
	colour_table_heading colour_name = "table-heading"
	colour_table_focus   colour_name = "table-focus" // the border of a table that has the keyboard
	colour_table_line    colour_name = "table-line"  // between columns. the light Tk theme draws them in shades of it

	colour_row_updated colour_name = "row-updated" // the background of a row with an update
	colour_row_muted   colour_name = "row-muted"
	colour_row_busy    colour_name = "row-busy"
	colour_row_warning colour_name = "row-warning"
	colour_row_error   colour_name = "row-error"

	colour_menu             colour_name = "menu"
	colour_menu_text        colour_name = "menu-text"
	colour_menu_disabled    colour_name = "menu-disabled"
	colour_menu_active      colour_name = "menu-active" // the item under the pointer
	colour_menu_active_text colour_name = "menu-active-text"

	colour_tooltip        colour_name = "tooltip"
	colour_tooltip_text   colour_name = "tooltip-text"
	colour_tooltip_border colour_name = "tooltip-border"
)

// the colours of everything the application draws, but for what the light Tk theme draws from images.
type Theme struct {
	Name     string // "dark", as a provider keeps it
	Label    string // "Dark theme"
	tk_theme string
	colours  map[colour_name]string
}

var theme_light = Theme{
	Name: "light", Label: "Light theme", tk_theme: "parade",
	colours: map[colour_name]string{
		colour_window:      "#f4f4f4",
		colour_text:        "#000000",
		colour_disabled:    "#8a8a8a",
		colour_field:       "#ffffff",
		colour_border:      "#999999",
		colour_divider:     "#d9d9d9",
		colour_focus:       "#0078d4",
		colour_raised:      "#f4f4f4",
		colour_hover:       "#fafafa",
		colour_select:      "#0078d4",
		colour_select_text: "#ffffff",
		colour_progress:    "#7c96a8", // drawn from an image, of about this colour
		colour_link:        "#1a5fb4",

		colour_table:         "#ffffff",
		colour_table_text:    "#222222",
		colour_table_stripe:  "#efefef",
		colour_table_select:  "#b0c4de",
		colour_table_heading: "#eeeeee",
		colour_table_line:    "#ffffff",
		colour_table_focus:   "#000000",

		colour_row_updated: "#faebd7",
		colour_row_muted:   "#898989",
		colour_row_busy:    "#1f5f9f",
		colour_row_warning: "#8a5a00",
		colour_row_error:   "#b00020",

		colour_menu:             "#dddddd",
		colour_menu_text:        "#222222",
		colour_menu_disabled:    "#7a7a7a",
		colour_menu_active:      "#0078d4",
		colour_menu_active_text: "#ffffff",

		colour_tooltip:        "#ffffe0",
		colour_tooltip_text:   "#222222",
		colour_tooltip_border: "#888888",
	},
}

// the palette of Dracula, MIT licensed: https://github.com/dracula/dracula-theme
// what each is for follows https://draculatheme.com/spec
const (
	dracula_background = "#282a36"
	dracula_darker     = "#21222c" // its "background dark"
	dracula_floating   = "#343746"
	dracula_selection  = "#44475a"
	dracula_foreground = "#f8f8f2"
	dracula_comment    = "#6272a4" // too dim for text on anything lighter than the background
	dracula_cyan       = "#8be9fd"
	dracula_orange     = "#ffb86c"
	dracula_red        = "#ff5555"
	dracula_purple     = "#bd93f9"
)

var theme_dark = Theme{
	Name: "dark", Label: "Dark theme", tk_theme: "bw_dark",
	colours: map[colour_name]string{
		colour_window:      dracula_background,
		colour_text:        dracula_foreground,
		colour_disabled:    dracula_comment,
		colour_field:       dracula_darker,
		colour_border:      dracula_selection,
		colour_divider:     dracula_selection,
		colour_focus:       dracula_purple,
		colour_raised:      dracula_floating,
		colour_hover:       dracula_selection,
		colour_select:      dracula_selection,
		colour_select_text: dracula_foreground,
		colour_progress:    dracula_purple,
		colour_link:        dracula_cyan,

		colour_table:         dracula_background,
		colour_table_text:    dracula_foreground,
		colour_table_stripe:  dracula_darker,
		colour_table_select:  dracula_selection,
		colour_table_heading: dracula_floating,
		colour_table_line:    dracula_selection,
		colour_table_focus:   dracula_purple,

		colour_row_updated: "#454e6d", // half way from the background to the comment, so that a busy row can be read
		colour_row_muted:   dracula_comment,
		colour_row_busy:    dracula_cyan,
		colour_row_warning: dracula_orange,
		colour_row_error:   dracula_red,

		colour_menu:             dracula_darker,
		colour_menu_text:        dracula_foreground,
		colour_menu_disabled:    dracula_comment,
		colour_menu_active:      dracula_selection,
		colour_menu_active_text: dracula_foreground,

		colour_tooltip:        dracula_floating,
		colour_tooltip_text:   dracula_foreground,
		colour_tooltip_border: dracula_comment,
	},
}

// the themes the user can choose from. the first is used when none is chosen.
var theme_list = []Theme{theme_light, theme_dark}

// returns the theme named `name`, and whether there is one.
func find_theme(name string) (Theme, bool) {
	idx := slices.IndexFunc(theme_list, func(theme Theme) bool { return theme.Name == name })
	if idx < 0 {
		return theme_list[0], false
	}
	return theme_list[idx], true
}

// returns the theme's colours as a Tcl list of names and values.
func (theme Theme) tcl_list() string {
	word_list := []string{}
	for _, name := range slices.Sorted(maps.Keys(theme.colours)) {
		word_list = append(word_list, string(name), theme.colours[name])
	}
	return tk.QuoteList(word_list)
}

// --- using a theme

// uses the theme named `name`, now or, before `GUIUI.Start`, as the GUI starts. nobody is told, as it is
// not the user's change. a name that is not a theme is logged, and the light theme used.
func (gui *GUIUI) SetTheme(name string) {
	theme, known := find_theme(name)
	if !known {
		slog.Warn("no such theme", "name", name, "using", theme.Name)
	}
	if !gui.has_window.Load() {
		gui.theme = theme
		return
	}
	gui.TkSync(func() { gui.use_theme(theme) })
}

// uses `theme` as the user asked, and tells the provider.
// must be called on the Tk thread.
func (gui *GUIUI) choose_theme(theme Theme) {
	if theme.Name == gui.theme.Name {
		return
	}
	gui.use_theme(theme)
	if fn := gui.OnThemeChange; fn != nil {
		gui.callbacks.add(func() { fn(theme.Name) })
	}
}

// colours everything there is, and what is made from now on, as `theme` has it.
// must be called on the Tk thread.
func (gui *GUIUI) use_theme(theme Theme) {
	gui.theme = theme
	// unsafe: the script holds the name of a Tk theme and a quoted list.
	if err := tk.MainInterp().UnsafeEval(fmt.Sprintf("::bw::theme::use %s %s", theme.tk_theme, theme.tcl_list())); err != nil {
		slog.Error("failed to use theme", "theme", theme.Name, "error", err)
	}
	for _, tab := range gui.TabList {
		for fkey := range tab.styled_rows.Clone().Iter() {
			if result := gui.row_result(tab.FkeyItemIndex[fkey]); result != nil {
				style_row(tab, fkey, *result)
			}
		}
		tab.raise_empty_message()
		if tab.properties != nil {
			tab.draw_properties() // its links are coloured one by one
		}
	}
	if gui.about != nil {
		gui.about.colour_links(theme)
	}
}

// returns an item for each theme, the one in use ticked.
func (gui *GUIUI) theme_items() []core.MenuItem {
	item_list := []core.MenuItem{core.MENU_SEP}
	for _, theme := range theme_list {
		item_list = append(item_list, core.MenuItem{
			Name:   theme.Label,
			Ticked: func(*core.App) bool { return gui.theme.Name == theme.Name },
			Fn:     func(*core.App) { gui.choose_theme(theme) },
		})
	}
	return item_list
}
