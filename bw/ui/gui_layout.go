package ui

import (
	"bw/core"
	"cmp"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/visualfc/atk/tk"
)

// a column a table is sorted by.
type SortColumn struct {
	Column     string // the title of the column
	Descending bool
}

// what the user can change about a table. plain data, so a provider can keep it.
type TableLayout struct {
	Columns []string     // titles of the columns shown, first to last
	Sort    []SortColumn // the first is sorted by first. empty is the provider's order
}

// a list of columns to start from. choosing one copies it.
type ColumnPreset struct {
	Name    string
	Columns []string
}

// returns `shown` with `title` in its usual place: after the nearest column before it in `offered`
// that is shown, or first when none is. a title already shown or not offered changes nothing.
func show_column(shown []string, title string, offered []string) []string {
	idx := slices.Index(offered, title)
	if idx < 0 || slices.Contains(shown, title) {
		return shown
	}
	for _, before := range slices.Backward(offered[:idx]) {
		if at := slices.Index(shown, before); at >= 0 {
			return slices.Insert(slices.Clone(shown), at+1, title)
		}
	}
	return slices.Insert(slices.Clone(shown), 0, title)
}

// returns `column_list` with those titled in `shown` first and in that order, and the rest hidden.
// titles that are not in it are ignored. when none are, it is returned as it is.
func arrange_columns(column_list []UIColumn, shown []string) []UIColumn {
	arranged := []UIColumn{}
	seen := mapset.NewSet[string]()
	for _, title := range shown {
		idx := slices.IndexFunc(column_list, func(col UIColumn) bool { return col.Title == title })
		if idx < 0 || !seen.Add(title) {
			continue
		}
		col := column_list[idx]
		col.Hidden = false
		arranged = append(arranged, col)
	}
	if len(arranged) == 0 {
		return column_list
	}
	for _, col := range column_list {
		if !seen.Contains(col.Title) {
			col.Hidden = true
			arranged = append(arranged, col)
		}
	}
	return arranged
}

// a queue of functions run one at a time, in order, off the thread adding them. adding never
// blocks.
type serial_queue struct {
	mu      sync.Mutex
	pending []func()
	running bool
}

func (q *serial_queue) add(fn func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = append(q.pending, fn)
	if q.running {
		return
	}
	q.running = true
	go func() {
		for {
			q.mu.Lock()
			if len(q.pending) == 0 {
				q.running = false
				q.mu.Unlock()
				return
			}
			next := q.pending[0]
			q.pending = q.pending[1:]
			q.mu.Unlock()
			next()
		}
	}()
}

// returns `true` when everything added has finished.
func (q *serial_queue) idle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return !q.running
}

// --- reading and applying a layout

// returns the columns shown and how the table is sorted, as they are now.
// must be called on the Tk thread.
func (tab *GUITab) layout() TableLayout {
	layout := TableLayout{Columns: []string{}, Sort: []SortColumn{}}
	for _, col := range tab.column_list {
		if !col.Hidden {
			layout.Columns = append(layout.Columns, col.Title)
		}
	}
	tree := tab.table_widj.Tablelist
	// unsafe: the script holds a widget id.
	out, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("list [%[1]s sortcolumnlist] [%[1]s sortorderlist]", tree.Id()))
	if err != nil {
		slog.Error("failed to read how the table is sorted", "tab", tab.title, "error", err)
		return layout
	}
	// "{2 0} {increasing decreasing}", or "2 increasing" for one column
	bits := strings.Fields(strings.NewReplacer("{", "", "}", "").Replace(out))
	known := known_columns(tree)
	for i := range len(bits) / 2 {
		idx, err := strconv.Atoi(bits[i])
		if err != nil || idx < 0 || idx >= len(known) {
			slog.Error("table is sorted by an unknown column", "tab", tab.title, "column", bits[i])
			continue
		}
		layout.Sort = append(layout.Sort, SortColumn{Column: known[idx], Descending: bits[len(bits)/2+i] == "decreasing"})
	}
	return layout
}

// tells the provider of the tab's layout when the user has changed it.
// must be called on the Tk thread.
func (tab *GUITab) layout_changed() {
	layout := tab.layout()
	if reflect.DeepEqual(layout, tab.known_layout) {
		return
	}
	tab.known_layout = layout
	if fn := tab.on_layout; fn != nil {
		tab.gui.callbacks.add(func() { fn(layout) })
	}
}

// makes the order of the declared columns that of the table, after the user drags one.
// a row's values are written in this order.
// must be called on the Tk thread.
func (tab *GUITab) column_moved() {
	known := known_columns(tab.table_widj.Tablelist)
	slices.SortStableFunc(tab.column_list, func(a, b UIColumn) int {
		return cmp.Compare(slices.Index(known, a.Title), slices.Index(known, b.Title))
	})
	apply_column_layout(tab) // a column dragged past one that is not declared comes back before it
	tab.layout_changed()
}

// shows the columns titled in `shown`, in that order.
// must be called on the Tk thread.
func (tab *GUITab) set_columns(shown []string) {
	tab.column_list = arrange_columns(tab.column_list, shown)
	apply_column_layout(tab)
}

// sorts the table by `sort_list`. a column that it does not have is ignored. when none are left the
// rows return to the order the provider gave them in.
// must be called on the Tk thread.
func (tab *GUITab) set_sort(sort_list []SortColumn) {
	tree := tab.table_widj.Tablelist
	known := known_columns(tree)
	idx_list, order_list := []string{}, []string{}
	for _, col := range sort_list {
		idx := slices.Index(known, col.Column)
		if idx < 0 {
			continue
		}
		idx_list = append(idx_list, core.IntToString(idx))
		order_list = append(order_list, map[bool]string{false: "increasing", true: "decreasing"}[col.Descending])
	}
	script := fmt.Sprintf("%s sortbycolumnlist %s %s", tree.Id(), tk.QuoteList(idx_list), tk.QuoteList(order_list))
	if len(idx_list) == 0 {
		if len(tab.known_layout.Sort) == 0 {
			return
		}
		script = fmt.Sprintf("::bw::tablelist::sort_by_rank %s %s", tree.Id(), tk.QuoteList(tab.insertion_order()))
	}
	// unsafe: the script holds a widget id, numbers, sort orders and quoted row keys.
	if err := tk.MainInterp().UnsafeEval(script); err != nil {
		slog.Error("failed to sort table", "tab", tab.title, "error", err)
	}
}

// returns the full key of every row in the order the provider gave them. rows are inserted in
// batches, each above the last.
func (tab *GUITab) insertion_order() []string {
	key_num := func(fkey string) int {
		num, _ := strconv.Atoi(strings.TrimPrefix(fkey, "k")) // tablelist counts up: "k0", "k1"
		return num
	}
	return slices.SortedFunc(maps.Keys(tab.row_batch), func(a, b string) int {
		return cmp.Or(cmp.Compare(tab.row_batch[b], tab.row_batch[a]), cmp.Compare(key_num(a), key_num(b)))
	})
}

// shows the columns of `layout` and sorts by its sorting. what the tab does not offer is ignored,
// and the provider is not told, as it is not the user's change.
func (tab *GUITab) ApplyLayout(layout TableLayout) {
	tab.gui.TkSync(func() {
		tab.set_columns(layout.Columns)
		tab.set_sort(layout.Sort)
		tab.known_layout = tab.layout()
	})
}

// changes the tab's layout to `layout`, as the user does with its headings and column menu: the
// provider is told.
func (tab *GUITab) ChangeLayout(layout TableLayout) {
	tab.gui.TkSync(func() {
		tab.set_columns(layout.Columns)
		tab.set_sort(layout.Sort)
		tab.layout_changed()
	})
}

// returns the layout of the tab's table as it is now.
func (tab *GUITab) Layout() TableLayout {
	var layout TableLayout
	tab.gui.TkSync(func() { layout = tab.layout() })
	return layout
}

// lets the user choose the columns of this tab, starting from any of `preset_list`.
// `on_change` is called with the layout after each change the user makes to the columns, their
// order or the sorting. calls are made one at a time, in order, off the Tk thread.
// call it after `SetColumnAttrs`.
func (tab *GUITab) OfferColumns(preset_list []ColumnPreset, on_change func(TableLayout)) {
	tab.gui.TkSync(func() {
		tab.preset_list = preset_list
		tab.on_layout = on_change
		tab.known_layout = tab.layout()
	})
}

// --- staying sorted

// the time between sorts of a table is at least this many times what the last one took, so a large
// table that keeps changing does not hold up everything else.
const RESORT_REST = 5

// sorts the table again, soon, when a row was added or changed since it was sorted.
// must be called on the Tk thread.
func (tab *GUITab) sort_again() {
	if !tab.needs_sort || tab.sort_queued {
		return
	}
	tab.sort_queued = true
	sort_now := func() {
		tab.sort_queued = false
		tab.needs_sort = false
		if len(tab.known_layout.Sort) == 0 {
			return
		}
		started := time.Now()
		// unsafe: the script holds a widget id.
		if err := tk.MainInterp().UnsafeEval(tab.table_widj.Tablelist.Id() + " refreshsorting"); err != nil {
			tab.draw_error("failed to sort table again", "tab", tab.title, "error", err)
		}
		tab.sort_after = time.Now().Add(RESORT_REST * time.Since(started))
	}
	if wait := time.Until(tab.sort_after); wait > 0 {
		time.AfterFunc(wait, func() { tk.Async(sort_now) })
		return
	}
	sort_now()
}

// returns `true` when the row `fkey` holds something else than `value_list` in a column the table
// is sorted by.
// must be called on the Tk thread, before the row is changed.
func (tab *GUITab) sorts_differently(fkey string, value_list []string) bool {
	for _, col := range tab.known_layout.Sort {
		idx := slices.IndexFunc(tab.column_list, func(c UIColumn) bool { return c.Title == col.Column })
		if idx < 0 {
			continue
		}
		current, err := tab.table_widj.Tablelist.CellCGet(fkey+","+core.IntToString(idx), "-text")
		if err != nil || current != value_list[idx] {
			return true
		}
	}
	return false
}

// --- the column menu

// adds the tab's presets, its columns with a tick when shown, and "No sorting" to `menu`.
// adds nothing when the tab does not offer a choice of columns.
// must be called on the Tk thread.
func (tab *GUITab) fill_column_menu(menu *tk.Menu) {
	menu.SetTearoff(false)
	if tab.on_layout == nil {
		return
	}
	set_columns := func(shown []string) {
		tab.set_columns(shown)
		tab.layout_changed()
	}
	for _, preset := range tab.preset_list {
		menu.AddAction(tk.NewActionEx(preset.Name, func() { set_columns(preset.Columns) }))
	}
	if len(tab.preset_list) > 0 {
		menu.AddSeparator()
	}
	layout := tab.layout()
	for _, title := range tab.offered {
		is_shown := slices.Contains(layout.Columns, title)
		action := tk.NewCheckActionEx(title, func() {
			if is_shown {
				set_columns(slices.DeleteFunc(layout.Columns, func(shown string) bool { return shown == title }))
			} else {
				set_columns(show_column(layout.Columns, title, tab.offered))
			}
		})
		action.SetChecked(is_shown)
		state := "normal"
		if is_shown && len(layout.Columns) == 1 {
			state = "disabled" // a table with no columns has no heading to bring one back from
		}
		menu.AddActionWithState(action, state)
	}
	menu.AddSeparator()
	state := "normal"
	if len(layout.Sort) == 0 {
		state = "disabled"
	}
	menu.AddActionWithState(tk.NewActionEx("No sorting", func() {
		tab.set_sort(nil)
		tab.layout_changed()
	}), state)
}

// adds "Columns" to the "View" menu `view`, listing the columns of the current tab each time it
// opens. returns a function that disables it when that tab has no choice of columns, to call when
// `view` opens.
// must be called on the Tk thread.
func (gui *GUIUI) add_columns_menu(view *tk.Menu) func() {
	gui.columns_menu = view.AddNewSubMenu("Columns")
	menu := gui.columns_menu
	menu.SetTearoff(false)
	err := menu.OnPostCommand(func() {
		// unsafe: the script holds a widget id.
		if err := tk.MainInterp().UnsafeEval(menu.Id() + " delete 0 end"); err != nil {
			slog.Error("failed to empty menu", "error", err)
			return
		}
		gui.current_tab().fill_column_menu(menu)
	})
	if err != nil {
		slog.Error("failed to create menu post command", "menu", "Columns", "error", err)
	}
	return func() {
		state := "disabled"
		if gui.current_tab().on_layout != nil {
			state = "normal"
		}
		// unsafe: the script holds a widget id and a state.
		if err := tk.MainInterp().UnsafeEval(fmt.Sprintf("%s entryconfigure Columns -state %s", view.Id(), state)); err != nil {
			slog.Error("failed to set the state of a menu item", "error", err)
		}
	}
}

// follows what the user does to the headings of the tab's table.
// must be called on the Tk thread, once.
func (tab *GUITab) bind_headings() {
	id := tab.table_widj.Tablelist.Id()
	tk.BindEvent(id, "<<TablelistColumnSorted>>", func(*tk.Event) { tab.layout_changed() })
	tk.BindEvent(id, "<<TablelistColumnsSorted>>", func(*tk.Event) { tab.layout_changed() })
	tk.BindEvent(id, "<<TablelistColumnMoved>>", func(*tk.Event) { tab.column_moved() })

	name := "::bw::heading_menu" + id // "::bw::heading_menu.notebook1.frame2.tablelist1"
	_, err := tk.MainInterp().CreateAction(name, func(args []string) {
		if tab.on_layout == nil || len(args) != 2 {
			return
		}
		x, _ := strconv.Atoi(args[0])
		y, _ := strconv.Atoi(args[1])
		menu := tk.NewMenu(tab.table_widj.Tablelist)
		tab.fill_column_menu(menu)
		tab.gui.PopupMenu(menu, x, y)
	})
	if err == nil {
		// tablelist's own binding resizes the column, so it is not reached
		// unsafe: the script holds a widget id and a name made from it.
		err = tk.MainInterp().UnsafeEval(fmt.Sprintf("bind [%s labeltag] <Button-3> {%s %%X %%Y; break}", id, name))
	}
	if err != nil {
		slog.Error("failed to add a menu to the table's headings", "error", err)
	}
}
