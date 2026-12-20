package ui

import (
	"bw/core"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/visualfc/atk/tk"
)

const fitting_ns_major = "fitting"

// a row with a short name, a version and a long description.
type fitting_item struct {
	Name    string
	Version string
	Desc    string
}

var fitting_item_keys = []string{core.ITEM_FIELD_NAME, "version", core.ITEM_FIELD_DESC}

func (item fitting_item) ItemKeys() []string { return fitting_item_keys }

func (item fitting_item) ItemMap() map[string]string {
	return map[string]string{core.ITEM_FIELD_NAME: item.Name, "version": item.Version, core.ITEM_FIELD_DESC: item.Desc}
}

func (item fitting_item) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}

func (item fitting_item) ItemChildren(*core.App) []core.Result { return nil }

var _ core.ItemInfo = fitting_item{}

// returns `count` results in the namespace `fitting/<minor>/item`, with the description `desc`.
func fitting_results(minor string, count int, desc string) []core.Result {
	ns := core.MakeNS(fitting_ns_major, minor, "item")
	result_list := []core.Result{}
	for i := range count {
		item := fitting_item{
			Name:    fmt.Sprintf("addon-%02d", i),
			Version: "1.2.3",
			Desc:    desc,
		}
		result_list = append(result_list, core.MakeResult(ns, item, fmt.Sprintf("%s-%02d", minor, i)))
	}
	return result_list
}

// the widths of one column of a table, in pixels, see Tablelist's `columnwidth`.
type column_measure struct {
	title     string
	hidden    bool
	width     string // the column's `-width` option
	requested int    // the width without stretching
	stretched int    // the width with stretching
	total     int    // the stretched width with the column's margins, the width of its label
}

// the widths of the columns of a table and the width of the space they share.
type table_measure struct {
	table_width int
	column_list []column_measure
}

// returns the total width of the visible columns.
func (m table_measure) columns_width() int {
	width := 0
	for _, col := range m.column_list {
		if !col.hidden {
			width += col.total
		}
	}
	return width
}

// returns the measure of the column titled `title`.
func (m table_measure) column(t *testing.T, title string) column_measure {
	t.Helper()
	for _, col := range m.column_list {
		if col.title == title {
			return col
		}
	}
	t.Fatalf("no column: %s", title)
	return column_measure{}
}

// returns the widths of the columns of `tab` and the width of its table's header, which
// the columns share. the header is the width of the table, less its borders.
func measure_table(t *testing.T, gui *GUIUI, tab *GUITab) table_measure {
	t.Helper()
	script := `
		set w %s
		set out [list [winfo width [set ::tablelist::ns${w}::data(hdr)]]]
		for {set c 0} {$c < [$w columncount]} {incr c} {
			lappend out [$w columncget $c -title] [$w columncget $c -hide] [$w columncget $c -width] \
				[$w columnwidth $c -requested] [$w columnwidth $c -stretched] [$w columnwidth $c -total]
		}
		set out`
	var out string
	var err error
	gui.TkSync(func() {
		out, err = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(script, tab.table_widj.Tablelist.Id()))
	})
	require.NoError(t, err)
	field_list := strings.Fields(out) // the test columns' titles have no spaces

	atoi := func(s string) int {
		n, err := strconv.Atoi(s)
		require.NoError(t, err, s)
		return n
	}
	m := table_measure{table_width: atoi(field_list[0])}
	for i := 1; i+5 < len(field_list); i += 6 {
		m.column_list = append(m.column_list, column_measure{
			title:     field_list[i],
			hidden:    field_list[i+1] == "1",
			width:     field_list[i+2],
			requested: atoi(field_list[i+3]),
			stretched: atoi(field_list[i+4]),
			total:     atoi(field_list[i+5]),
		})
	}
	return m
}

// waits until `cond` holds for the table of `tab`, failing with the last measure when it
// never does. Tablelist stretches its columns at idle time, after a resize.
func eventually_table(t *testing.T, gui *GUIUI, tab *GUITab, label string, cond func(table_measure) bool) table_measure {
	t.Helper()
	var m table_measure
	ok := assert.Eventually(t, func() bool {
		m = measure_table(t, gui, tab)
		return cond(m)
	}, 5*time.Second, 20*time.Millisecond, label)
	if !ok {
		t.Logf("%s: last measure: %+v", label, m)
	}
	return m
}

// whether the visible columns fill the table exactly, leaving no blank space.
func filled(m table_measure) bool {
	return m.columns_width() == m.table_width
}

// asks for the main window to be `width` by `height` pixels and returns true once it is.
// returns false when the window does not take that width: a window manager can keep a
// window's size.
func request_window_size(gui *GUIUI, width int, height int) bool {
	gui.TkSync(func() { tk.MainInterp().UnsafeEval(fmt.Sprintf("wm geometry . %dx%d", width, height)) })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var out string
		gui.TkSync(func() { out, _ = tk.MainInterp().UnsafeEvalAsString("winfo width .") })
		if out == strconv.Itoa(width) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// narrows the table of `tab` to about `width` pixels by opening the details pane and
// placing the sash between them, and waits until the table has that width.
// this does not depend on the window manager, as the window's size does.
func narrow_table(t *testing.T, gui *GUIUI, tab *GUITab, width int) {
	t.Helper()
	before := measure_table(t, gui, tab)
	gui.TkSync(func() { tab.OpenDetails() })
	eventually_table(t, gui, tab, "the details pane opens", func(m table_measure) bool { return m.table_width < before.table_width })
	// the sash exists once the details pane is laid out
	eventually_table(t, gui, tab, "the table narrows", func(m table_measure) bool {
		gui.TkSync(func() { tk.MainInterp().UnsafeEval(fmt.Sprintf("%s sash place 0 %d 0", tab.paned.Id(), width)) })
		return m.table_width <= width
	})
}

// closes the details pane of `tab` so its table takes the window's width again, and waits
// until the columns fill the table.
func widen_table(t *testing.T, gui *GUIUI, tab *GUITab) {
	t.Helper()
	gui.TkSync(func() { tab.CloseDetails() })
	eventually_table(t, gui, tab, "filled again", filled)
}

// returns the screen position just inside the right border of the label of column `col`
// of `tab`, where a press starts a resize.
// skips the test when there is no xdotool to drive the pointer with.
func label_border(t *testing.T, gui *GUIUI, tab *GUITab, col int) (int, int) {
	t.Helper()
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	script := "set l [%s labelpath %d]; list [expr {[winfo rootx $l] + [winfo width $l] - 2}] [expr {[winfo rooty $l] + [winfo height $l] / 2}]"
	var out string
	var err error
	gui.TkSync(func() {
		out, err = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(script, tab.table_widj.Tablelist.Id(), col))
	})
	require.NoError(t, err)
	var x, y int
	_, err = fmt.Sscanf(out, "%d %d", &x, &y)
	require.NoError(t, err)
	return x, y
}

// drags the right border of column `col` of `tab` by `dx` pixels with a real pointer.
func drag_label_border(t *testing.T, gui *GUIUI, tab *GUITab, col int, dx int) {
	t.Helper()
	x, y := label_border(t, gui, tab, col)
	steps := 10
	xdotool(t, "mousemove", strconv.Itoa(x), strconv.Itoa(y), "mousedown", "1")
	for i := 1; i <= steps; i++ {
		time.Sleep(10 * time.Millisecond)
		xdotool(t, "mousemove", strconv.Itoa(x+dx*i/steps), strconv.Itoa(y))
	}
	xdotool(t, "mouseup", "1")
	park_pointer(t)
}

// right-sizes column `col` of `tab` by double-clicking its label's right border.
func right_size_column(t *testing.T, gui *GUIUI, tab *GUITab, col int) {
	t.Helper()
	x, y := label_border(t, gui, tab, col)
	xdotool_double_click(t, x, y)
}

// returns the index of the column titled `title` in `m`.
func column_index(t *testing.T, m table_measure, title string) int {
	t.Helper()
	for i, col := range m.column_list {
		if col.title == title {
			return i
		}
	}
	t.Fatalf("no column: %s", title)
	return -1
}

// the columns of a fitting tab: a fit name, a fit version capped at 15 characters and a
// stretch description.
func fitting_columns() []UIColumn {
	return []UIColumn{
		{Title: core.ITEM_FIELD_NAME},
		{Title: "version", MaxWidth: 15},
		{Title: core.ITEM_FIELD_DESC, Stretch: true, MinWidth: 20, MaxWidth: 100},
	}
}

// a description wider than the tables in these tests.
var long_desc = strings.Repeat("a long description of the addon ", 6)

// adds a tab titled `minor` showing five fitting rows with the description `desc`,
// declares `column_list` and shows the tab.
func fitting_tab(t *testing.T, app *core.App, gui *GUIUI, minor string, column_list []UIColumn, desc string) *GUITab {
	t.Helper()
	gui.AddTab(minor, func(r core.Result) bool { return r.NS.Major == fitting_ns_major && r.NS.Minor == minor })
	tab := gui.GetTab(minor)
	if column_list != nil {
		tab.SetColumnAttrs(column_list)
	}
	app.AddReplaceResults(fitting_results(minor, 5, desc)...).Wait()
	gui.WaitForIdle()
	show_tab(t, gui, tab)
	return tab
}

func column_fitting_subtests(t *testing.T, app *core.App, gui *GUIUI) {
	gui_for_pointer = gui

	tab := fitting_tab(t, app, gui, "fitting", fitting_columns(), long_desc)
	request_window_size(gui, 900, 400)
	if m := measure_table(t, gui, tab); m.columns_width() > m.table_width {
		t.Skipf("the %dpx table is too narrow for its %dpx of columns", m.table_width, m.columns_width())
	}

	t.Run("a wide table is filled by its stretch column", func(t *testing.T) {
		m := eventually_table(t, gui, tab, "filled", filled)
		desc := m.column(t, core.ITEM_FIELD_DESC)
		assert.Greater(t, desc.stretched, desc.requested, "the description takes the blank space")
		name := m.column(t, core.ITEM_FIELD_NAME)
		assert.Equal(t, name.requested, name.stretched, "the name does not stretch")
		assert.Equal(t, "0", name.width, "the name is a fit column")

		// the width in pixels of `text` in the table's font
		text_width := func(text string) int {
			var width int
			gui.TkSync(func() {
				width, _ = tk.MainInterp().UnsafeEvalAsInt(fmt.Sprintf("font measure [%s cget -font] {%s}", tab.table_widj.Tablelist.Id(), text))
			})
			return width
		}
		assert.GreaterOrEqual(t, name.requested, text_width("addon-04"), "the name shows its widest value")
		assert.Less(t, desc.stretched, text_width(long_desc), "the description is truncated")
	})

	t.Run("a fit column with a maximum width is capped", func(t *testing.T) {
		gui.AddTab("fitting-cap", func(r core.Result) bool { return r.NS.Major == fitting_ns_major && r.NS.Minor == "fitting-cap" })
		cap_tab := gui.GetTab("fitting-cap")
		cap_tab.SetColumnAttrs([]UIColumn{
			{Title: core.ITEM_FIELD_NAME, MaxWidth: 4},
			{Title: core.ITEM_FIELD_DESC},
		})
		app.AddReplaceResults(fitting_results("fitting-cap", 1, long_desc)...).Wait()
		gui.WaitForIdle()
		show_tab(t, gui, cap_tab)
		m := measure_table(t, gui, cap_tab)
		capped := m.column(t, core.ITEM_FIELD_NAME)
		uncapped := m.column(t, core.ITEM_FIELD_DESC)
		assert.Less(t, capped.requested, uncapped.requested/4, "the name is capped at 4 characters")
		show_tab(t, gui, tab)
	})

	t.Run("the details pane opening and closing keeps the table filled", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		gui.TkSync(func() { tab.OpenDetails() })
		narrower := eventually_table(t, gui, tab, "filled with the details pane open", func(m table_measure) bool {
			return filled(m) && m.table_width < before.table_width
		})
		assert.Less(t, narrower.column(t, core.ITEM_FIELD_DESC).stretched, before.column(t, core.ITEM_FIELD_DESC).stretched)
		gui.TkSync(func() { tab.CloseDetails() })
		eventually_table(t, gui, tab, "filled with the details pane closed", func(m table_measure) bool {
			return filled(m) && m.table_width == before.table_width
		})
	})

	t.Run("a table narrower than the minimum keeps its widths and scrolls", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		narrow_table(t, gui, tab, 250)
		m := eventually_table(t, gui, tab, "the description at its minimum width", func(m table_measure) bool {
			desc := m.column(t, core.ITEM_FIELD_DESC)
			return desc.stretched == desc.requested
		})
		assert.Greater(t, m.columns_width(), m.table_width, "the columns are wider than the table")
		for _, title := range []string{core.ITEM_FIELD_NAME, "version"} {
			assert.Equal(t, before.column(t, title).total, m.column(t, title).total, "%s keeps its width", title)
		}
		var xview string
		gui.TkSync(func() { xview, _ = tk.MainInterp().UnsafeEvalAsString(tab.table_widj.Tablelist.Id() + " xview") })
		assert.NotEqual(t, "0.0 1.0", xview, "the table scrolls horizontally")
		widen_table(t, gui, tab)
	})

	t.Run("two stretch columns share the blank space by their widths", func(t *testing.T) {
		two_tab := fitting_tab(t, app, gui, "fitting-two", []UIColumn{
			{Title: core.ITEM_FIELD_NAME, Stretch: true, MinWidth: 10},
			{Title: "version"},
			{Title: core.ITEM_FIELD_DESC, Stretch: true, MinWidth: 20},
		}, long_desc)
		m := eventually_table(t, gui, two_tab, "filled", filled)
		name := m.column(t, core.ITEM_FIELD_NAME)
		desc := m.column(t, core.ITEM_FIELD_DESC)
		name_share := float64(name.stretched - name.requested)
		desc_share := float64(desc.stretched - desc.requested)
		require.Greater(t, name_share, 0.0)
		assert.InDelta(t, 2.0, desc_share/name_share, 0.1, "the description is twice as wide, so takes twice the share")
		show_tab(t, gui, tab)
	})

	t.Run("the last visible column stretches when no stretch column is visible", func(t *testing.T) {
		hidden_desc := fitting_columns()
		hidden_desc[2].Hidden = true
		tab.SetColumnAttrs(hidden_desc)
		m := eventually_table(t, gui, tab, "filled by the version", filled)
		assert.True(t, m.column(t, core.ITEM_FIELD_DESC).hidden)
		version := m.column(t, "version")
		assert.Greater(t, version.stretched, version.requested, "the version takes the blank space")

		tab.SetColumnAttrs(fitting_columns())
		m = eventually_table(t, gui, tab, "filled by the description", filled)
		version = m.column(t, "version")
		assert.Equal(t, version.requested, version.stretched, "the version returns to its own width")
		desc := m.column(t, core.ITEM_FIELD_DESC)
		assert.Greater(t, desc.stretched, desc.requested)
	})

	t.Run("a tab that declares no columns stretches its last column", func(t *testing.T) {
		open_tab := fitting_tab(t, app, gui, "fitting-open", nil, "short")
		m := eventually_table(t, gui, open_tab, "filled", filled)
		last := m.column_list[len(m.column_list)-1]
		assert.Greater(t, last.stretched, last.requested, "the last column takes the blank space")
		for _, col := range m.column_list {
			assert.Equal(t, "0", col.width, "%s is a fit column", col.title)
		}
		show_tab(t, gui, tab)
	})

	t.Run("declared visibility is applied", func(t *testing.T) {
		vis_tab := fitting_tab(t, app, gui, "fitting-visibility", []UIColumn{
			{Title: core.ITEM_FIELD_NAME},
			{Title: "version", Hidden: true},
			{Title: core.ITEM_FIELD_DESC},
		}, long_desc)
		m := measure_table(t, gui, vis_tab)
		assert.True(t, m.column(t, "version").hidden, "hidden on the first declaration")
		assert.False(t, m.column(t, core.ITEM_FIELD_DESC).hidden)

		vis_tab.SetColumnAttrs([]UIColumn{
			{Title: core.ITEM_FIELD_DESC},
			{Title: "version"},
		})
		m = measure_table(t, gui, vis_tab)
		assert.False(t, m.column(t, "version").hidden, "shown again")
		assert.True(t, m.column(t, core.ITEM_FIELD_NAME).hidden, "a column not declared is hidden")
		assert.Equal(t, []string{core.ITEM_FIELD_DESC, "version", core.ITEM_FIELD_NAME}, []string{m.column_list[0].title, m.column_list[1].title, m.column_list[2].title}, "declared order first")
		var tree_col string
		gui.TkSync(func() {
			tree_col, _ = tk.MainInterp().UnsafeEvalAsString(vis_tab.table_widj.Tablelist.Id() + " cget -treecolumn")
		})
		assert.Equal(t, "0", tree_col, "the tree is in the first visible column")

		vis_tab.SetColumnAttrs([]UIColumn{
			{Title: core.ITEM_FIELD_DESC, Hidden: true},
			{Title: "version"},
		})
		gui.TkSync(func() {
			tree_col, _ = tk.MainInterp().UnsafeEvalAsString(vis_tab.table_widj.Tablelist.Id() + " cget -treecolumn")
		})
		assert.Equal(t, "1", tree_col, "the tree moves to the first visible column")
		show_tab(t, gui, tab)
	})

	t.Run("a column created by rows takes its widths when first declared", func(t *testing.T) {
		late_tab := fitting_tab(t, app, gui, "fitting-late", nil, long_desc)
		assert.Equal(t, "0", measure_table(t, gui, late_tab).column(t, core.ITEM_FIELD_DESC).width, "a fit column before its declaration")
		late_tab.SetColumnAttrs(fitting_columns())
		m := eventually_table(t, gui, late_tab, "filled", filled)
		assert.Equal(t, "20", m.column(t, core.ITEM_FIELD_DESC).width, "the description rests at its minimum width")
		show_tab(t, gui, tab)
	})

	t.Run("rows show their columns again after an empty declaration", func(t *testing.T) {
		empty_tab := fitting_tab(t, app, gui, "fitting-empty", fitting_columns(), long_desc)
		empty_tab.SetColumnAttrs(nil)
		for _, col := range measure_table(t, gui, empty_tab).column_list {
			assert.True(t, col.hidden, "%s is hidden by the empty declaration", col.title)
		}
		app.AddReplaceResults(fitting_results("fitting-empty", 6, long_desc)[5:]...).Wait()
		gui.WaitForIdle()
		m := measure_table(t, gui, empty_tab)
		for _, title := range fitting_item_keys {
			assert.False(t, m.column(t, title).hidden, "%s is shown again", title)
		}
		var stretch string
		gui.TkSync(func() {
			stretch, _ = tk.MainInterp().UnsafeEvalAsString(empty_tab.table_widj.Tablelist.Id() + " cget -stretch")
		})
		assert.Equal(t, strconv.Itoa(len(m.column_list)-1), stretch, "the last column stretches")
		show_tab(t, gui, tab)
	})

	t.Run("a placeholder row's text is in the first visible column", func(t *testing.T) {
		gui.AddTab("fitting-lazy", func(r core.Result) bool { return r.NS.Major == lazy_ns_major && r.ID == "fitting-lazy-dir" })
		lazy_tab := gui.GetTab("fitting-lazy")
		lazy_tab.SetColumnAttrs([]UIColumn{{Title: "ns", Hidden: true}, {Title: core.ITEM_FIELD_NAME}})
		app.AddReplaceResults(core.MakeResult(core.MakeNS(lazy_ns_major, "fs", "dir"), lazy_item{Name: "fitting-lazy-dir", Dirs: 1}, "fitting-lazy-dir")).Wait()
		gui.WaitForIdle()
		var text string
		gui.TkSync(func() {
			fkey, present := lazy_tab.placeholder_rows["fitting-lazy-dir"]
			require.True(t, present, "the lazy row has a placeholder")
			text, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s cellcget %s,1 -text", lazy_tab.table_widj.Tablelist.Id(), fkey))
		})
		assert.Equal(t, "...", text)

		lazy_tab.SetColumnAttrs([]UIColumn{{Title: "ns"}, {Title: core.ITEM_FIELD_NAME, Hidden: true}})
		var ns_text, name_text string
		gui.TkSync(func() {
			fkey := lazy_tab.placeholder_rows["fitting-lazy-dir"]
			ns_text, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s cellcget %s,0 -text", lazy_tab.table_widj.Tablelist.Id(), fkey))
			name_text, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s cellcget %s,1 -text", lazy_tab.table_widj.Tablelist.Id(), fkey))
		})
		assert.Equal(t, "...", ns_text, "the text follows the first visible column")
		assert.Equal(t, "", name_text, "the hidden column's text is removed")
	})

	t.Run("an invalid declaration panics and changes nothing", func(t *testing.T) {
		before := measure_table(t, gui, tab)
		assert.Panics(t, func() {
			tab.SetColumnAttrs([]UIColumn{{Title: core.ITEM_FIELD_DESC, Stretch: true}})
		})
		after := measure_table(t, gui, tab)
		assert.Equal(t, before, after)
	})

	t.Run("dragging a fit column narrower widens the stretch column", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		name_idx := column_index(t, before, core.ITEM_FIELD_NAME)
		drag_label_border(t, gui, tab, name_idx, -20)
		m := eventually_table(t, gui, tab, "filled after the drag", func(m table_measure) bool {
			return filled(m) && m.column(t, core.ITEM_FIELD_NAME).total < before.column(t, core.ITEM_FIELD_NAME).total
		})
		gained := m.column(t, core.ITEM_FIELD_DESC).total - before.column(t, core.ITEM_FIELD_DESC).total
		lost := before.column(t, core.ITEM_FIELD_NAME).total - m.column(t, core.ITEM_FIELD_NAME).total
		assert.Equal(t, lost, gained, "the description takes what the name gave up")
	})

	t.Run("right-sizing a fit column returns it to its values' width", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		name_idx := column_index(t, before, core.ITEM_FIELD_NAME)
		right_size_column(t, gui, tab, name_idx)
		m := eventually_table(t, gui, tab, "filled after right-sizing", func(m table_measure) bool {
			return filled(m) && m.column(t, core.ITEM_FIELD_NAME).width == "0"
		})
		assert.Greater(t, m.column(t, core.ITEM_FIELD_NAME).total, before.column(t, core.ITEM_FIELD_NAME).total, "the name shows its values again")
	})

	t.Run("redeclaring the columns keeps a width the user chose", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		version_idx := column_index(t, before, "version")
		drag_label_border(t, gui, tab, version_idx, 30)
		dragged := eventually_table(t, gui, tab, "filled after the drag", func(m table_measure) bool {
			return filled(m) && m.column(t, "version").width != "0"
		})
		tab.SetColumnAttrs(fitting_columns())
		m := eventually_table(t, gui, tab, "filled after redeclaring", filled)
		assert.Equal(t, dragged.column(t, "version").width, m.column(t, "version").width)
	})

	t.Run("dragging one of two stretch columns keeps the chosen width", func(t *testing.T) {
		two_tab := gui.GetTab("fitting-two")
		show_tab(t, gui, two_tab)
		before := eventually_table(t, gui, two_tab, "filled", filled)
		name_idx := column_index(t, before, core.ITEM_FIELD_NAME)
		drag_label_border(t, gui, two_tab, name_idx, -30)
		m := eventually_table(t, gui, two_tab, "filled after the drag", func(m table_measure) bool {
			return filled(m) && m.column(t, core.ITEM_FIELD_NAME).total < before.column(t, core.ITEM_FIELD_NAME).total
		})
		assert.InDelta(t, before.column(t, core.ITEM_FIELD_NAME).total-30, m.column(t, core.ITEM_FIELD_NAME).total, 2, "the name shows the chosen width")
		assert.Greater(t, m.column(t, core.ITEM_FIELD_DESC).total, before.column(t, core.ITEM_FIELD_DESC).total, "the description takes the difference")
		show_tab(t, gui, tab)
	})

	t.Run("dragging the only stretch column narrower lowers its base width", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		desc_idx := column_index(t, before, core.ITEM_FIELD_DESC)
		// to half its minimum width, below the base it had
		target := before.column(t, core.ITEM_FIELD_DESC).requested / 2
		drag_label_border(t, gui, tab, desc_idx, target-before.column(t, core.ITEM_FIELD_DESC).stretched)
		m := eventually_table(t, gui, tab, "filled after the drag", func(m table_measure) bool {
			return filled(m) && m.column(t, core.ITEM_FIELD_DESC).requested < before.column(t, core.ITEM_FIELD_DESC).requested
		})
		assert.Equal(t, before.column(t, core.ITEM_FIELD_DESC).total, m.column(t, core.ITEM_FIELD_DESC).total, "the description takes the blank space again")

		narrow_table(t, gui, tab, 250)
		narrow := eventually_table(t, gui, tab, "the description at its new base", func(m table_measure) bool {
			desc := m.column(t, core.ITEM_FIELD_DESC)
			return desc.stretched == desc.requested
		})
		assert.Less(t, narrow.column(t, core.ITEM_FIELD_DESC).requested, before.column(t, core.ITEM_FIELD_DESC).requested)
		widen_table(t, gui, tab)
	})

	t.Run("right-sizing a stretch column makes it as wide as its values", func(t *testing.T) {
		before := eventually_table(t, gui, tab, "filled", filled)
		desc_idx := column_index(t, before, core.ITEM_FIELD_DESC)
		right_size_column(t, gui, tab, desc_idx)
		m := eventually_table(t, gui, tab, "right-sized", func(m table_measure) bool {
			return m.column(t, core.ITEM_FIELD_DESC).width == "0"
		})
		assert.Greater(t, m.column(t, core.ITEM_FIELD_DESC).requested, before.column(t, core.ITEM_FIELD_DESC).requested, "the description is as wide as its values")
		var cursor string
		gui.TkSync(func() {
			cursor, _ = tk.MainInterp().UnsafeEvalAsString(tab.table_widj.Tablelist.Id() + " cget -cursor")
		})
		assert.NotEqual(t, "watch", cursor, "the busy cursor is restored")
	})

	t.Run("a background error restores a table's busy cursor", func(t *testing.T) {
		id := tab.table_widj.Tablelist.Id()
		gui.TkSync(func() {
			tk.MainInterp().UnsafeEval(id + " setbusycursor; after idle {error {a test error while the table is busy}}")
		})
		assert.Eventually(t, func() bool {
			var cursor string
			gui.TkSync(func() { cursor, _ = tk.MainInterp().UnsafeEvalAsString(id + " cget -cursor") })
			return cursor != "watch"
		}, 5*time.Second, 20*time.Millisecond)
	})
}
