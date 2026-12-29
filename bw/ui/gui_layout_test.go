package ui

import (
	"bw/core"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"testing/quick"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

func Test_show_column(t *testing.T) {
	offered := []string{"a", "b", "c", "d"}
	cases := []struct {
		label    string
		shown    []string
		title    string
		expected []string
	}{
		{"after the nearest one before it", []string{"a", "d"}, "c", []string{"a", "c", "d"}},
		{"where that one was dragged to", []string{"d", "b", "a"}, "c", []string{"d", "b", "c", "a"}},
		{"first, when none before it is shown", []string{"c", "d"}, "a", []string{"a", "c", "d"}},
		{"already shown", []string{"b", "a"}, "a", []string{"b", "a"}},
		{"not offered", []string{"a"}, "z", []string{"a"}},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, show_column(c.shown, c.title, offered), c.label)
	}
}

func Test_arrange_columns(t *testing.T) {
	given := []UIColumn{{Title: "a"}, {Title: "b", MaxWidth: 5}, {Title: "c", Hidden: true}}
	cases := []struct {
		label    string
		shown    []string
		expected []UIColumn
	}{
		{"in the order given", []string{"c", "a"}, []UIColumn{{Title: "c"}, {Title: "a"}, {Title: "b", MaxWidth: 5, Hidden: true}}},
		{"unknown and repeated", []string{"z", "b", "b"}, []UIColumn{{Title: "b", MaxWidth: 5}, {Title: "a", Hidden: true}, {Title: "c", Hidden: true}}},
		{"none known", []string{"z"}, given},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, arrange_columns(given, c.shown), c.label)
	}
}

// arranging never loses, adds or repeats a column.
func Test_arrange_columns__property(t *testing.T) {
	property := func(count uint8, shown []uint8) bool {
		column_list, title_list := []UIColumn{}, []string{}
		for i := range int(count % 20) {
			column_list = append(column_list, UIColumn{Title: fmt.Sprint(i)})
		}
		for _, i := range shown {
			title_list = append(title_list, fmt.Sprint(i%25))
		}
		return assert.ElementsMatch(t, column_titles(column_list), column_titles(arrange_columns(column_list, title_list)))
	}
	assert.NoError(t, quick.Check(property, nil))
}

// moves the pointer to the middle of the heading of the column titled `title`.
// `dx` moves it further to the right.
func point_at_heading(t *testing.T, gui *GUIUI, tab *GUITab, title string, dx int) {
	t.Helper()
	position := ""
	gui.TkSync(func() {
		id := tab.table_widj.Tablelist.Id()
		position, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(
			"update idletasks; set l [%s labelpath %d]; list [expr {[winfo rootx $l] + [winfo width $l]/2 + %d}] [expr {[winfo rooty $l] + 8}]", id, tab.column_index(title), dx))
	})
	use_pointer(t, append([]string{"mousemove"}, strings.Fields(position)...)...)
}

// runs `xdotool` with `args`, then gives Tk time to see the event.
func use_pointer(t *testing.T, args ...string) {
	t.Helper()
	xdotool(t, args...)
	time.Sleep(60 * time.Millisecond)
}

// returns the label and state of each entry of the menu `menu`, such as "[x] name" or
// "(No sorting)" when it is disabled. separators are "--".
// must be called on the Tk thread.
func menu_entries(menu *tk.Menu) []string {
	out := []string{}
	eval := func(script string) string {
		val, _ := tk.MainInterp().UnsafeEvalAsString(menu.Id() + " " + script)
		return val
	}
	last := eval("index end")
	for i := 0; last != "" && last != "none"; i++ {
		kind := eval(fmt.Sprintf("type %d", i))
		label := "--"
		if kind != "separator" {
			label = eval(fmt.Sprintf("entrycget %d -label", i))
			if kind == "checkbutton" {
				tick, _ := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("set [%s entrycget %d -variable]", menu.Id(), i))
				label = map[string]string{"1": "[x] ", "0": "[ ] "}[tick] + label
			}
			if eval(fmt.Sprintf("entrycget %d -state", i)) == "disabled" {
				label = "(" + label + ")"
			}
		}
		out = append(out, label)
		if fmt.Sprint(i) == last {
			break
		}
	}
	return out
}

// chooses the entry labelled `label` in the column menu of `tab`.
func choose_column_entry(t *testing.T, gui *GUIUI, tab *GUITab, label string) {
	t.Helper()
	gui.TkSync(func() {
		menu := tk.NewMenu(tab.table_widj.Tablelist)
		tab.fill_column_menu(menu)
		// labels are made by the tests
		_, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s invoke {%s}", menu.Id(), label))
		assert.NoError(t, err)
		tk.DestroyWidget(menu)
	})
}

// part of `Test_gui_live`, see there.
func check_layout(t *testing.T, gui *GUIUI) {
	app := gui.App()
	const name_col, desc_col = core.ITEM_FIELD_NAME, core.ITEM_FIELD_DESC

	ns := core.MakeNS(fitting_ns_major, "layout", "item")
	gui.AddTab("layout", func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab("layout")
	columns := []UIColumn{{Title: name_col}, {Title: "size"}, {Title: "version"}, {Title: desc_col, Stretch: true, MinWidth: 20}}
	tab.SetColumnAttrs(columns)
	item := func(id string, name string, version string) core.Result {
		return core.MakeResult(ns, fitting_item{Name: name, Version: version, Desc: "about " + name}, id)
	}
	app.AddReplaceResults(item("1", "b", "2"), item("2", "a", "2"), item("3", "e", "1")).Wait()
	gui.WaitForIdle()

	told := []TableLayout{}
	tab.OfferColumns([]ColumnPreset{{Name: "Small", Columns: []string{name_col, "version"}}}, func(layout TableLayout) { told = append(told, layout) })
	layout := func() TableLayout {
		gui.WaitForIdle()
		var actual TableLayout
		gui.TkSync(func() { actual = tab.layout() })
		return actual
	}
	shown := func(title string) []string {
		gui.WaitForIdle()
		var actual []string
		gui.TkSync(func() { actual, _ = tab.ColumnText(title) })
		return actual
	}
	apply := func(layout TableLayout) { tab.ApplyLayout(layout); gui.WaitForIdle(); told = nil }

	gui.SetActiveTab("layout")
	pointer := os_has_pointer(gui)

	t.Run("a layout is applied and nobody is told", func(t *testing.T) {
		given := TableLayout{Columns: []string{"version", "bogus", name_col}, Sort: []SortColumn{{Column: "version"}, {Column: "bogus"}, {Column: name_col, Descending: true}}}
		tab.ApplyLayout(given)
		expected := TableLayout{Columns: []string{"version", name_col}, Sort: []SortColumn{{Column: "version"}, {Column: name_col, Descending: true}}}
		assert.Equal(t, expected, layout())
		assert.Equal(t, []string{"e", "b", "a"}, shown(name_col))
		assert.Empty(t, told)
	})

	t.Run("sorting by its headings is told", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		apply(TableLayout{Columns: []string{name_col, "version"}})
		point_at_heading(t, gui, tab, "version", 0)
		use_pointer(t, "click", "1")
		point_at_heading(t, gui, tab, name_col, 0)
		use_pointer(t, "keydown", "Shift_L", "click", "1", "keyup", "Shift_L")
		gui.WaitForIdle()
		expected := []TableLayout{
			{Columns: []string{name_col, "version"}, Sort: []SortColumn{{Column: "version"}}},
			{Columns: []string{name_col, "version"}, Sort: []SortColumn{{Column: "version"}, {Column: name_col}}},
		}
		assert.Equal(t, expected, told)
		assert.Equal(t, []string{"e", "a", "b"}, shown(name_col))
	})

	t.Run("a column stays where it is dragged and holds its own values", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		apply(TableLayout{Columns: []string{name_col, "size", "version"}})
		point_at_heading(t, gui, tab, "version", 0)
		use_pointer(t, "mousedown", "1")
		point_at_heading(t, gui, tab, "size", 0)
		point_at_heading(t, gui, tab, name_col, 0)
		point_at_heading(t, gui, tab, name_col, -25)
		use_pointer(t, "mouseup", "1")
		assert.Equal(t, []string{"version", name_col, "size"}, layout().Columns)
		if assert.Len(t, told, 1) {
			assert.Equal(t, []string{"version", name_col, "size"}, told[0].Columns)
		}

		app.UpdateResult("1", func(r core.Result) core.Result { r.Item = fitting_item{Name: "bb", Version: "22"}; return r }).Wait()
		app.AddReplaceResults(item("4", "d", "3")).Wait()
		assert.ElementsMatch(t, []string{"d", "bb", "a", "e"}, shown(name_col))
		assert.ElementsMatch(t, []string{"3", "22", "2", "1"}, shown("version"))
		gui.TkSync(func() {
			assert.Equal(t, "bb", tab.RowCell("1", name_col))
			assert.Equal(t, "22", tab.RowCell("1", "version"))
		})

		choose_column_entry(t, gui, tab, "size")
		assert.Equal(t, []string{"version", name_col}, layout().Columns)
		app.RemoveResult("4").Wait()
		app.AddReplaceResults(item("1", "b", "2")).Wait()
	})

	t.Run("the column menu", func(t *testing.T) {
		apply(TableLayout{Columns: []string{name_col, "size", "version"}})
		entries := func() []string {
			var actual []string
			gui.TkSync(func() {
				menu := tk.NewMenu(tab.table_widj.Tablelist)
				tab.fill_column_menu(menu)
				actual = menu_entries(menu)
				tk.DestroyWidget(menu)
			})
			return actual
		}
		assert.Equal(t, []string{"Small", "--", "[x] " + name_col, "[x] size", "[x] version", "[ ] " + desc_col, "--", "(No sorting)"}, entries())

		choose_column_entry(t, gui, tab, "size")
		assert.Equal(t, []string{name_col, "version"}, layout().Columns)

		choose_column_entry(t, gui, tab, name_col)
		assert.Equal(t, []string{"Small", "--", "[ ] " + name_col, "[ ] size", "([x] version)", "[ ] " + desc_col, "--", "(No sorting)"}, entries())

		choose_column_entry(t, gui, tab, "Small")
		choose_column_entry(t, gui, tab, "size")
		assert.Equal(t, []string{name_col, "size", "version"}, layout().Columns)
		assert.Equal(t, []string{name_col, "size", "version"}, told[len(told)-1].Columns)
	})

	t.Run("sorting is removed", func(t *testing.T) {
		apply(TableLayout{Columns: []string{name_col, "version"}})
		expected := shown(name_col)
		apply(TableLayout{Columns: []string{name_col, "version"}, Sort: []SortColumn{{Column: name_col}}})
		assert.Equal(t, []string{"a", "b", "e"}, shown(name_col))
		choose_column_entry(t, gui, tab, "No sorting")
		assert.Equal(t, expected, shown(name_col))
		assert.Equal(t, []TableLayout{{Columns: []string{name_col, "version"}, Sort: []SortColumn{}}}, told)
	})

	t.Run("a heading's menu opens and leaves its width alone", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		opened := 0
		gui.PopupMenu = func(*tk.Menu, int, int) { opened++ }
		defer func() { gui.PopupMenu = popup_menu }()
		width := func() (out string) { gui.TkSync(func() { out = tab.ColumnOption(desc_col, "-width") }); return out }
		apply(TableLayout{Columns: []string{name_col, desc_col}})
		expected := width()
		point_at_heading(t, gui, tab, desc_col, 0)
		use_pointer(t, "click", "3")
		gui.WaitForIdle()
		assert.Equal(t, 1, opened)
		assert.Equal(t, expected, width())
	})

	t.Run("View has the columns of the current tab", func(t *testing.T) {
		gui.RebuildMenu()
		view := func(tab_title string) (entries []string, columns []string) {
			gui.SetActiveTab(tab_title)
			gui.WaitForIdle()
			gui.TkSync(func() {
				// opening a menu runs its -postcommand
				_, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("eval [%s cget -postcommand]; eval [%s cget -postcommand]", gui.menus["View"].menu.Id(), gui.columns_menu.Id()))
				assert.NoError(t, err)
				entries, columns = menu_entries(gui.menus["View"].menu), menu_entries(gui.columns_menu)
			})
			return entries, columns
		}
		entries, columns := view("layout")
		assert.Contains(t, entries, "Columns")
		assert.Contains(t, columns, "Small")
		entries, columns = view("everything")
		assert.Contains(t, entries, "(Columns)")
		assert.Empty(t, columns)
		gui.SetActiveTab("layout")
	})

	t.Run("a sorted table stays sorted", func(t *testing.T) {
		apply(TableLayout{Columns: []string{name_col, "version"}, Sort: []SortColumn{{Column: name_col}}})
		child := item("3/1", "z", "1")
		child.ParentID = "3"
		app.AddReplaceResults(item("5", "c", "1"), child).Wait()
		assert.Equal(t, []string{"a", "b", "c", "e"}, shown(name_col))

		gui.TkSync(func() {
			tab.expand_row(tab.ItemFkeyIndex["3"])
			tab.table_widj.SelectionClearRange("0", "end")
			tab.table_widj.SelectionSet(tab.ItemFkeyIndex["2"])
		})
		second := item("3/2", "y", "1")
		second.ParentID = "3"
		app.AddReplaceResults(item("2", "d", "2"), second).Wait()
		assert.Equal(t, []string{"b", "c", "d", "e"}, shown(name_col))
		gui.TkSync(func() {
			assert.True(t, tab.table_widj.SelectionIncludes(tab.ItemFkeyIndex["2"]))
			assert.True(t, tab.RowExpanded("3"))
			key_list, _ := tab.table_widj.Tablelist.ChildKeys(tab.ItemFkeyIndex["3"])
			names := []string{}
			for _, key := range key_list {
				names = append(names, tab.row_cells[key][name_col])
			}
			assert.Equal(t, []string{"y", "z"}, names)
		})
		assert.Empty(t, told)
	})
}

// returns `true` when tests can use the pointer and keyboard: `xdotool` is installed
// and the GUI's window is on screen.
func os_has_pointer(gui *GUIUI) bool {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return false
	}
	gui.Show()
	gui.WaitForIdle()
	mapped := false
	gui.TkSync(func() { mapped, _ = tk.MainInterp().UnsafeEvalAsBool("update; winfo viewable .") })
	return mapped
}

// changing one row of a sorted table of 6,126 rows, the size of the short catalogue.
func Benchmark_sorted_table(b *testing.B) {
	if os.Getenv("DISPLAY") == "" {
		b.Skip("no X display, run under xvfb-run")
	}
	app := core.Start()
	app.SetDataDir(b.TempDir())
	defer app.Stop()
	var wg sync.WaitGroup
	gui := MakeGUI(app, &wg)
	app.AddObserver(gui)
	gui.Start().Wait()
	defer gui.Stop()

	gui.AddTab("sorted", func(core.Result) bool { return true })
	tab := gui.GetTab("sorted")
	tab.SetColumnAttrs(fitting_columns())
	gui.Show()
	result_list := fitting_results("sorted", 6126, "a description")
	app.AddReplaceResults(result_list...).Wait()
	tab.ApplyLayout(TableLayout{Columns: fitting_item_keys, Sort: []SortColumn{{Column: core.ITEM_FIELD_NAME}}})
	gui.WaitForIdle()

	change := func(fn func(i int, item *fitting_item)) func(*testing.B) {
		return func(b *testing.B) {
			for i := range b.N {
				app.UpdateResult(result_list[100].ID, func(r core.Result) core.Result {
					item := r.Item.(fitting_item)
					fn(i, &item)
					r.Item = item
					return r
				}).Wait()
				gui.WaitForIdle()
				gui.TkSync(func() { tab.sort_after = time.Time{} })
			}
		}
	}
	b.Run("a column it is not sorted by", change(func(i int, item *fitting_item) { item.Version = fmt.Sprint(i) }))
	b.Run("the column it is sorted by", change(func(i int, item *fitting_item) { item.Name = fmt.Sprintf("addon-%02d-%d", i*7, i) }))
}
