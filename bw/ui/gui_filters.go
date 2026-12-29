package ui

import (
	"bw/core"
	"log/slog"
	"maps"
	"slices"
	"strings"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/visualfc/atk/tk"
)

// a filter and what the user has chosen in it. `chosen` is replaced, never changed, so a search off
// the Tk thread can read a copy.
type filter_state struct {
	core.TabFilter
	chosen []string // the values wanted. none matches every row
	all    bool     // a row must have all of `chosen`, not any. only for a filter with a separator
}

// returns the values in `cell`: one, or several when the filter's column holds several. a blank cell
// has none.
func cell_values(cell string, filter core.TabFilter) []string {
	if cell == "" {
		return nil
	}
	if filter.Separator == "" {
		return []string{cell}
	}
	return strings.Split(cell, filter.Separator)
}

// returns `true` when a row with the given `cells`, column title => value, has the values chosen.
func (fs filter_state) matches(cells map[string]string) bool {
	if len(fs.chosen) == 0 {
		return true
	}
	value_list := cell_values(cells[fs.Column], fs.TabFilter)
	has := func(wanted string) bool { return slices.Contains(value_list, wanted) }
	if fs.all {
		return !slices.ContainsFunc(fs.chosen, func(wanted string) bool { return !has(wanted) })
	}
	return slices.ContainsFunc(fs.chosen, has)
}

// returns the values the filter's column has in the rows `row_cells`, sorted, each once.
func column_values(row_cells map[string]map[string]string, filter core.TabFilter) []string {
	seen := mapset.NewThreadUnsafeSet[string]()
	for _, cells := range row_cells {
		seen.Append(cell_values(cells[filter.Column], filter)...)
	}
	return slices.Sorted(slices.Values(seen.ToSlice()))
}

// a filter with its controls in the search bar.
type tab_filter struct {
	filter_state
	tick          *tk.CheckButton // for a filter with one value
	menu_button   *tk.MenuButton  // the values, or "any of" and "all of" for a filter with a separator
	value_buttons []*tk.Button    // each value chosen, for a filter with a separator
	frame         *tk.Frame       // holds the controls of a filter with a separator
}

// returns the tab's filter for the column titled `column`, or nil when it has none.
// must be called on the Tk thread.
func (tab *GUITab) find_filter(column string) *tab_filter {
	for _, filter := range tab.filter_list {
		if filter.Column == column {
			return filter
		}
	}
	return nil
}

// returns the function deciding which rows the tab shows: those matching what is chosen in every
// filter now, and the tab's search function. returns nil when the tab has neither.
// must be called on the Tk thread. the function can be called from any other.
func (tab *GUITab) row_filter() SearchFilter {
	if tab.search_fn == nil && len(tab.filter_list) == 0 {
		return nil
	}
	search_fn := tab.search_fn
	active := []filter_state{}
	for _, filter := range tab.filter_list {
		if len(filter.chosen) > 0 {
			active = append(active, filter.filter_state)
		}
	}
	return func(text string, row map[string]string) bool {
		for _, filter := range active {
			if !filter.matches(row) {
				return false
			}
		}
		return search_fn == nil || search_fn(text, row)
	}
}

// --- changing what is chosen

// sets the values wanted in the filter for `column`, and shows the rows that match.
// does nothing when the tab has no such filter.
// must be called on the Tk thread.
func (tab *GUITab) set_filter(column string, value_list []string) {
	filter := tab.find_filter(column)
	if filter == nil {
		return
	}
	filter.chosen = value_list
	if len(value_list) == 0 {
		filter.all = false
	}
	tab.filters_changed()
}

// sets the values wanted in the filter for `column`, see `set_filter`, from off the Tk thread.
func (tab *GUITab) ChooseFilter(column string, value_list ...string) {
	tab.gui.TkSync(func() { tab.set_filter(column, value_list) })
}

// sets whether a row must have all of the values chosen in the filter for `column`, not any.
// must be called on the Tk thread.
func (tab *GUITab) set_filter_all(column string, all bool) {
	if filter := tab.find_filter(column); filter != nil {
		filter.all = all
		tab.filters_changed()
	}
}

// adds `value` to those wanted in the filter for `column`, or removes it when it is one.
// must be called on the Tk thread.
func (tab *GUITab) toggle_filter_value(column string, value string) {
	filter := tab.find_filter(column)
	if filter == nil {
		return
	}
	without := slices.DeleteFunc(slices.Clone(filter.chosen), func(chosen string) bool { return chosen == value })
	if len(without) == len(filter.chosen) {
		without = append(without, value)
	}
	tab.set_filter(column, without)
}

// empties the search box and every filter, without showing the rows again.
// must be called on the Tk thread.
func (tab *GUITab) reset_search() {
	if tab.search_entry.Text() != "" {
		tab.search_entry.SetText("")
	}
	for _, filter := range tab.filter_list {
		filter.chosen, filter.all = nil, false
	}
}

// empties the search box and every filter, and shows every row.
// must be called on the Tk thread.
func (tab *GUITab) clear_search() {
	tab.reset_search()
	tab.filters_changed()
}

// draws the controls and shows the rows that match them.
// must be called on the Tk thread.
func (tab *GUITab) filters_changed() {
	for _, filter := range tab.filter_list {
		tab.draw_filter(filter)
	}
	tab.ApplySearchFilter(tab.search_entry.Text())
}

// --- controls

// adds the controls of each filter in `filter_list` to the search bar, and "Clear".
// a filter for a column the tab does not have is logged and left out.
// must be called on the Tk thread.
func (tab *GUITab) add_filters(filter_list []core.TabFilter) {
	for _, declared := range filter_list {
		if !slices.ContainsFunc(tab.column_list, func(col UIColumn) bool { return col.Title == declared.Column }) {
			slog.Warn("provider adds a filter for a column that does not exist", "tab", tab.title, "column", declared.Column)
			continue
		}
		filter := &tab_filter{filter_state: filter_state{TabFilter: declared}}
		tab.filter_list = append(tab.filter_list, filter)
		switch {
		case declared.Only != "":
			filter.tick = tk.NewCheckButton(tab.search_bar, declared.Label)
			filter.tick.SetChecked(false)
			filter.tick.OnCommand(func() { tab.toggle_filter_value(declared.Column, declared.Only) })
			tab.pack_control(tab.search_bar, filter.tick)
		case declared.Separator != "":
			filter.frame = tk.NewFrame(tab.search_bar)
			filter.menu_button = tab.new_menu_button(filter.frame, func(menu *tk.Menu) {
				for _, all := range []bool{false, true} {
					menu.AddAction(tk.NewActionEx(any_or_all(all), func() { tab.set_filter_all(declared.Column, all) }))
				}
			})
			tab.pack_control(filter.frame, filter.menu_button)
		default:
			filter.menu_button = tab.new_menu_button(tab.search_bar, func(menu *tk.Menu) { tab.fill_filter_menu(menu, filter) })
			tab.pack_control(tab.search_bar, filter.menu_button)
		}
	}
	if len(tab.filter_list) > 0 && tab.clear_button == nil {
		tab.clear_button = tk.NewButton(tab.search_bar, "Clear")
		tab.clear_button.OnCommand(tab.clear_search)
		tab.pack_control(tab.search_bar, tab.clear_button)
	}
	for _, filter := range tab.filter_list {
		tab.draw_filter(filter)
	}
	tab.draw_clear()
}

// removes every filter and its controls.
// must be called on the Tk thread.
func (tab *GUITab) remove_filters() {
	for _, filter := range tab.filter_list {
		if filter.tick != nil {
			tk.DestroyWidget(filter.tick)
		}
		if filter.menu_button != nil {
			tk.DestroyWidget(filter.menu_button)
		}
		if filter.frame != nil {
			tk.DestroyWidget(filter.frame)
		}
	}
	tab.filter_list = nil
	if tab.clear_button != nil {
		tk.DestroyWidget(tab.clear_button)
		tab.clear_button = nil
	}
}

// puts `widget` after the others on the left of `parent`. a pack layout is not used, as it would put
// the buttons on the right there too.
func (tab *GUITab) pack_control(parent tk.Widget, widget tk.Widget) {
	if err := tk.Pack(widget, tk.PackAttrInMaster(parent), tk.PackAttrSideLeft(), tk.PackAttrPadx(4)); err != nil {
		slog.Error("failed to add a control", "tab", tab.title, "error", err)
	}
}

// returns a button opening a menu that `fill` fills each time.
func (tab *GUITab) new_menu_button(parent tk.Widget, fill func(*tk.Menu)) *tk.MenuButton {
	button := tk.NewMenuButton(parent, "")
	menu := tk.NewMenu(button)
	menu.SetTearoff(false)
	err := menu.OnPostCommand(func() {
		// unsafe: the script holds a widget id.
		if err := tk.MainInterp().UnsafeEval(menu.Id() + " delete 0 end"); err != nil {
			slog.Error("failed to empty menu", "error", err)
			return
		}
		fill(menu)
	})
	if err == nil {
		err = button.SetMenu(menu)
	}
	if err != nil {
		slog.Error("failed to create a menu button", "tab", tab.title, "error", err)
	}
	return button
}

// adds the values the filter's column has now to `menu`, and those chosen, which are ticked.
// must be called on the Tk thread.
func (tab *GUITab) fill_filter_menu(menu *tk.Menu, filter *tab_filter) {
	value_list := append(column_values(tab.row_cells, filter.TabFilter), filter.chosen...)
	slices.Sort(value_list)
	for _, value := range slices.Compact(value_list) {
		action := tk.NewCheckActionEx(value, func() { tab.toggle_filter_value(filter.Column, value) })
		action.SetChecked(slices.Contains(filter.chosen, value))
		menu.AddAction(action)
	}
}

func any_or_all(all bool) string {
	if all {
		return "all of"
	}
	return "any of"
}

// draws what is chosen in `filter`.
// must be called on the Tk thread.
func (tab *GUITab) draw_filter(filter *tab_filter) {
	switch {
	case filter.tick != nil:
		filter.tick.SetChecked(len(filter.chosen) > 0)

	case filter.frame != nil:
		for _, button := range filter.value_buttons {
			tk.DestroyWidget(button)
		}
		filter.value_buttons = nil
		filter.menu_button.SetText(filter.Label + ": " + any_or_all(filter.all))
		// an empty frame keeps its last size, so it is taken out of the bar
		tk.PackRemove(filter.frame)
		if len(filter.chosen) == 0 {
			return
		}
		for _, value := range filter.chosen {
			button := tk.NewButton(filter.frame, value+" ✕")
			// the button is destroyed by its own command, once that has finished
			button.OnCommand(func() { tk.Async(func() { tab.toggle_filter_value(filter.Column, value) }) })
			tab.pack_control(filter.frame, button)
			filter.value_buttons = append(filter.value_buttons, button)
		}
		if err := tk.Pack(filter.frame, tk.PackAttrInMaster(tab.search_bar), tk.PackAttrSideLeft(), tk.PackAttrBefore(tab.clear_button)); err != nil {
			slog.Error("failed to show a filter", "tab", tab.title, "column", filter.Column, "error", err)
		}

	default:
		text := "any"
		if len(filter.chosen) > 0 {
			text = strings.Join(filter.chosen, ", ")
		}
		filter.menu_button.SetText(filter.Label + ": " + text)
	}
}

// enables "Clear" when there is something to clear.
// must be called on the Tk thread.
func (tab *GUITab) draw_clear() {
	if tab.clear_button == nil {
		return
	}
	state := tk.StateDisable
	if tab.search_entry.Text() != "" || slices.ContainsFunc(tab.filter_list, func(filter *tab_filter) bool { return len(filter.chosen) > 0 }) {
		state = tk.StateNormal
	}
	tab.clear_button.SetState(state)
}

// --- choosing from a cell

// opens a menu of the values in the cell of the column titled `title` in the row `fkey`, at `x`, `y` on
// the screen. choosing one filters the tab titled `filter_tab` by it: this tab, keeping its other
// filters and its search, or another, which is brought to the front with nothing else in force.
// a blank cell opens nothing.
// must be called on the Tk thread.
func (tab *GUITab) open_value_menu(fkey string, title string, filter_tab string, x int, y int) {
	target := tab.gui.GetTab(filter_tab)
	if target == nil {
		return
	}
	filter := target.find_filter(title)
	if filter == nil {
		return
	}
	value_list := cell_values(tab.row_cells[fkey][title], filter.TabFilter)
	if len(value_list) == 0 {
		return
	}
	menu := tk.NewMenu(tab.table_widj.Tablelist)
	menu.SetTearoff(false)
	for _, value := range value_list {
		menu.AddAction(tk.NewActionEx(value, func() {
			if target != tab {
				target.reset_search()
				tab.gui.set_active_tab(filter_tab)
			}
			if !slices.Contains(filter.chosen, value) {
				target.toggle_filter_value(title, value)
			}
		}))
	}
	tab.gui.PopupMenu(menu, x, y)
}

// --- staying in force

// shows or hides the rows added or changed since the last search, so that they match it too.
// must be called on the Tk thread.
func (tab *GUITab) search_again() {
	changed := tab.changed_rows
	tab.changed_rows = nil
	fn := tab.row_filter()
	if len(changed) == 0 || fn == nil {
		return
	}
	text := tab.search_entry.Text()
	if tab.searching {
		tab.Search(text) // the one in flight does not know of these rows
		return
	}
	cells := map[string]map[string]string{}
	for _, fkey := range changed {
		if row, present := tab.row_cells[fkey]; present {
			cells[fkey] = row
		}
	}
	hidden := tab.hidden_rows.Intersect(mapset.NewSet(slices.Collect(maps.Keys(cells))...))
	to_hide, to_show := hide_delta(hidden, rows_to_hide(cells, fn, text))
	apply_hidden(tab, to_hide, to_show)
}
