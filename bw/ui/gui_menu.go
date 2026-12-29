package ui

import (
	"bw/core"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/visualfc/atk/tk"
)

var function_key = regexp.MustCompile(`^F([1-9]|1[0-2])$`)

// returns Tk's name for `key`, a key as it is shown beside a menu item: a function key, or Ctrl, Alt or
// both, perhaps with Shift, and a letter or digit.
//
//	"F5" => "<F5>"
//	"Ctrl+Q" => "<Control-q>"
//	"Alt+1" => "<Alt-Key-1>", as "<Alt-1>" is a mouse button
func tk_key(key string) (string, error) {
	bits := strings.Split(key, "+")
	name := bits[len(bits)-1]
	var modifiers strings.Builder
	shifted := false
	for _, bit := range bits[:len(bits)-1] {
		tk_name, known := map[string]string{"Ctrl": "Control-", "Alt": "Alt-", "Shift": "Shift-"}[bit]
		if !known {
			return "", fmt.Errorf("unknown modifier %q in the key %q", bit, key)
		}
		modifiers.WriteString(tk_name)
		shifted = shifted || bit == "Shift"
	}
	switch {
	case function_key.MatchString(name):
		return "<" + modifiers.String() + name + ">", nil
	case modifiers.String() == "" || modifiers.String() == "Shift-":
		return "", fmt.Errorf("the key %q would be typed into text boxes", key)
	case len(name) == 1 && name >= "0" && name <= "9":
		return "<" + modifiers.String() + "Key-" + name + ">", nil
	case len(name) == 1 && name >= "A" && name <= "Z":
		if !shifted {
			name = strings.ToLower(name)
		}
		return "<" + modifiers.String() + name + ">", nil
	}
	return "", fmt.Errorf("unknown key %q", key)
}

// returns the index of the letter to underline in each of `name_list`: the first that no name before it
// has, or -1 when there is none.
//
//	"Catalogue", "Cache" => 0, 1
func menu_underlines(name_list []string) []int {
	used := mapset.NewThreadUnsafeSet[rune]()
	idx_list := []int{}
	for _, name := range name_list {
		idx_list = append(idx_list, slices.IndexFunc([]rune(name), func(letter rune) bool {
			return unicode.IsLetter(letter) && used.Add(unicode.ToLower(letter))
		}))
	}
	return idx_list
}

// an item of a menu in the menu bar.
type menu_entry struct {
	item    core.MenuItem
	service *core.Service // nil when it calls `item.Fn`
	idx     int           // its place in the menu
	action  *tk.Action
}

// returns `true` when the item can be used now.
func (entry menu_entry) enabled(app *core.App) bool {
	return entry.service == nil || entry.service.IsApplicable(app, nil)
}

// a menu in the menu bar.
type bar_menu struct {
	menu       *tk.Menu
	entry_list []menu_entry
	size       int // the items in it, separators and submenus too
}

// does what choosing `entry` does.
// must be called on the Tk thread.
func (gui *GUIUI) choose_entry(entry menu_entry) {
	if entry.service == nil {
		entry.item.Fn(gui.App())
		return
	}
	gui.invoke_service(*entry.service, entry.item.ArgList...)
}

// ticks and disables the items of `bar` as the application is now.
// must be called on the Tk thread, as the menu opens.
func (gui *GUIUI) update_menu(bar *bar_menu) {
	for _, entry := range bar.entry_list {
		state := "normal"
		if !entry.enabled(gui.App()) {
			state = "disabled"
		}
		bar.menu.SetEntryState(entry.idx, state)
		if entry.item.Ticked != nil {
			entry.action.SetChecked(entry.item.Ticked(gui.App()))
		}
	}
}

// opens the menu named `name`, without showing it, and returns its items, those disabled in brackets and
// those ticked with "✔ ". returns nil when there is no such menu.
func (gui *GUIUI) MenuItems(name string) []string {
	var item_list []string
	gui.TkSync(func() {
		bar := gui.menus[name]
		if bar == nil {
			return
		}
		gui.update_menu(bar)
		for _, entry := range bar.entry_list {
			text := entry.item.Name
			if entry.item.Ticked != nil && entry.action.IsChecked() {
				text = "✔ " + text
			}
			if !entry.enabled(gui.App()) {
				text = "(" + text + ")"
			}
			item_list = append(item_list, text)
		}
	})
	return item_list
}

// does what choosing the item `item_name` of the menu `menu_name` does. returns `false` when there is no
// such item or it is disabled.
func (gui *GUIUI) ChooseMenuItem(menu_name string, item_name string) bool {
	chosen := false
	gui.TkSync(func() {
		bar := gui.menus[menu_name]
		if bar == nil {
			return
		}
		for _, entry := range bar.entry_list {
			if entry.item.Name == item_name && entry.enabled(gui.App()) {
				gui.choose_entry(entry)
				chosen = true
				return
			}
		}
	})
	return chosen
}

// adds each of `item_list` to `bar`.
// panics when an item's service does not exist.
// must be called on the Tk thread.
func (gui *GUIUI) add_menu_items(bar *bar_menu, item_list []core.MenuItem) {
	for _, item := range item_list {
		idx := bar.size
		bar.size++
		if item.Name == core.MENU_SEP.Name {
			bar.menu.AddSeparator()
			continue
		}
		entry := menu_entry{item: item, idx: idx}
		if item.ServiceID != "" {
			service, err := gui.App().FindService(item.ServiceID)
			if err != nil {
				slog.Error("service with ID not found for submenu", "service-id", item.ServiceID, "submenu-name", item.Name)
				panic("programing error")
			}
			entry.service = &service
		}
		if item.Ticked != nil {
			entry.action = tk.NewCheckAction(item.Name)
		} else {
			entry.action = tk.NewAction(item.Name)
		}
		entry.action.OnCommand(func() { gui.choose_entry(entry) })
		bar.menu.AddAction(entry.action)
		bar.entry_list = append(bar.entry_list, entry)
		if item.Key != "" && gui.bind_key(entry) {
			// unsafe: the script holds a widget id, a number and a valid key.
			if err := tk.MainInterp().UnsafeEval(fmt.Sprintf("%s entryconfigure %d -accelerator %s", bar.menu.Id(), idx, item.Key)); err != nil {
				slog.Error("failed to show the key of a menu item", "item", item.Name, "error", err)
			}
		}
	}
}

// has the key of `entry` do what choosing it does, unless it is disabled, whatever has the keyboard.
// returns `false` when the key is not valid or already used, which is logged.
// must be called on the Tk thread.
func (gui *GUIUI) bind_key(entry menu_entry) bool {
	event, err := tk_key(entry.item.Key)
	if err != nil {
		slog.Warn("menu item has a key that cannot be used", "item", entry.item.Name, "error", err)
		return false
	}
	if other, taken := gui.bound_keys[event]; taken {
		slog.Warn("menu item has the key of another", "item", entry.item.Name, "key", entry.item.Key, "used-by", other)
		return false
	}
	err = tk.BindEvent(".", event, func(*tk.Event) {
		if entry.enabled(gui.App()) {
			gui.choose_entry(entry)
		}
	})
	if err != nil {
		slog.Error("failed to bind a key", "item", entry.item.Name, "key", entry.item.Key, "error", err)
		return false
	}
	gui.bound_keys[event] = entry.item.Name
	return true
}

// forgets the keys of the menus built before.
// must be called on the Tk thread.
func (gui *GUIUI) unbind_keys() {
	for event := range gui.bound_keys {
		if err := tk.ClearBindEvent(".", event); err != nil {
			slog.Error("failed to forget a key", "key", event, "error", err)
		}
	}
	gui.bound_keys = map[string]string{}
}

// returns the items showing each tab, the current one ticked.
func (gui *GUIUI) tab_items() []core.MenuItem {
	item_list := []core.MenuItem{}
	for _, tab := range gui.TabList {
		item_list = append(item_list, core.MenuItem{
			Name:   tab.title,
			Ticked: func(*core.App) bool { return gui.current_tab() == tab },
			Fn:     func(*core.App) { gui.set_active_tab(tab.title) },
		})
	}
	if len(item_list) > 0 {
		item_list = append([]core.MenuItem{core.MENU_SEP}, append(item_list, core.MENU_SEP)...)
	}
	return item_list
}

// builds the menu bar from the app's menus, merged with the GUI's own entries. its items stay as they
// are: only which are ticked and which are disabled is worked out as a menu opens. a menu with nothing
// in it is disabled.
// must be called on the Tk thread.
func build_menu(gui *GUIUI, parent tk.Widget) *tk.Menu {
	pre_menu_data := []core.Menu{
		{Name: "File"},
		{Name: "Edit"},
		{Name: "View"},
		{Name: "Provider Services", MenuItemList: build_provider_services_menu(gui)},
	}

	post_menu_data := []core.Menu{
		{Name: "File", MenuItemList: []core.MenuItem{
			core.MENU_SEP,
			{Name: "Quit", Key: "Ctrl+Q", Fn: func(*core.App) { gui.Stop() }},
		}},
		{Name: "Edit", MenuItemList: build_edit_menu()},
		{Name: "View", MenuItemList: gui.tab_items()},
		{Name: "Help", MenuItemList: []core.MenuItem{
			//{Name: "Debug", Fn: func() { fmt.Println(tk.MainInterp().EvalAsStringList(`wtree::wtree`)) }},
			{Name: "About", Fn: func(*core.App) { gui.open_about() }},
		}},
	}

	// 'sandwich' the provider menu between the default menu structure (File, Edit, View, etc),
	// and the items that should appear at the end of the menus ('Help', 'File->Quit', etc)
	final_menu := core.MergeMenus(pre_menu_data, slices.Clone(gui.App().Menu))
	final_menu = core.MergeMenus(final_menu, post_menu_data)

	gui.unbind_keys()
	gui.menus = map[string]*bar_menu{}
	gui.menu_bar = tk.NewMenu(parent)
	gui.menu_bar.SetTearoff(false) // it is an entry, which would come before the menus
	name_list := []string{}
	for _, menu := range final_menu {
		name_list = append(name_list, menu.Name)
	}
	for i, underline := range menu_underlines(name_list) {
		menu := final_menu[i]
		bar := &bar_menu{menu: gui.menu_bar.AddNewSubMenu(menu.Name)}
		bar.menu.SetTearoff(false)
		gui.menus[menu.Name] = bar
		gui.add_menu_items(bar, menu.MenuItemList)

		update_columns_item := func() {}
		if menu.Name == "View" {
			update_columns_item = gui.add_columns_menu(bar.menu)
			bar.size++
			gui.add_menu_items(bar, gui.theme_items())
		}
		err := bar.menu.OnPostCommand(func() {
			update_columns_item()
			gui.update_menu(bar)
		})
		if err != nil {
			slog.Error("failed to create menu post command", "menu", menu.Name, "error", err)
		}

		state := "normal"
		if len(menu.MenuItemList) == 0 && menu.Name != "View" {
			state = "disabled"
		}
		// unsafe: the script holds a widget id, numbers and a state.
		err = tk.MainInterp().UnsafeEval(fmt.Sprintf("%s entryconfigure %d -underline %d -state %s", gui.menu_bar.Id(), i, underline, state))
		if err != nil {
			slog.Error("failed to set up menu", "menu", menu.Name, "error", err)
		}
	}
	return gui.menu_bar
}

// --- about

// the About window.
type about_window struct {
	window *tk.Window
	lines  []*tk.Label // the title, then a line of text each
	links  []*tk.Label // those of `lines` that are links
}

// colours the links as `theme` has them.
// must be called on the Tk thread.
func (about *about_window) colour_links(theme Theme) {
	for _, label := range about.links {
		// unsafe: the script holds a widget id and a colour.
		if err := tk.MainInterp().UnsafeEval(label.Id() + " configure -foreground " + theme.colours[colour_link]); err != nil {
			slog.Error("failed to colour a link", "error", err)
		}
	}
}

// shows what the application is, with a line of text each. one that is a link is opened by clicking it.
// does nothing when it is already open.
// must be called on the Tk thread.
func (gui *GUIUI) open_about() {
	if gui.about != nil {
		return
	}
	title, message := about_text(gui.App().State())
	about := &about_window{window: tk.NewWindow()}
	gui.about = about
	close_about := func() {
		if gui.about == about {
			gui.about = nil
			tk.DestroyWidget(about.window)
			// unsafe: the script is a constant.
			if err := tk.MainInterp().UnsafeEval("focus -force [focus -lastfor .]"); err != nil {
				slog.Error("failed to give the main window the keyboard", "error", err)
			}
		}
	}
	about.window.SetTitle(title)
	about.window.OnClose(func() bool { close_about(); return false })
	tk.BindEvent(about.window.Id(), "<Escape>", func(*tk.Event) { close_about() })

	body := tk.NewVPackLayout(about.window)
	body.SetPaddingN(20, 12)
	for i, line := range append([]string{title}, strings.Split(message, "\n")...) {
		label := tk.NewLabel(body, line)
		about.lines = append(about.lines, label)
		body.AddWidgetEx(label, tk.FillX, false, tk.AnchorWest)
		style := ""
		if i == 0 {
			style = "-font " + GUI_FONT_BOLD
		} else if _, is_link := core.LinkTarget(line); is_link {
			about.links = append(about.links, label)
			style = "-cursor hand2"
			label.BindEvent("<Button-1>", func(*tk.Event) { gui.open_link(line) })
		}
		if style != "" {
			// unsafe: the script holds a widget id and constants.
			if err := tk.MainInterp().UnsafeEval(label.Id() + " configure " + style); err != nil {
				slog.Error("failed to style a line of text", "error", err)
			}
		}
	}
	about.colour_links(gui.theme)
	button := tk.NewButton(body, "Close")
	button.OnCommand(close_about)
	body.AddWidget(button)

	about.window.SetResizable(false, false)
	about.window.Center(gui.mw)
	about.window.ShowNormal()
	// unsafe: the script holds a widget id.
	if err := tk.MainInterp().UnsafeEval("focus " + button.Id()); err != nil {
		slog.Error("failed to give the About window the keyboard", "error", err)
	}
}
