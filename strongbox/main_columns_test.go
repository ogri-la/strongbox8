package main

import (
	"bw/core"
	"bw/ui"
	"fmt"
	"slices"
	strongbox "strongbox/src"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/visualfc/atk/tk"
)

// each tab declares valid columns with one stretch column.
func Test_tab_columns(t *testing.T) {
	type stretch struct {
		title     string
		min_width int
		max_width int
	}
	cases := []struct {
		tab      string
		given    []ui.UIColumn
		expected stretch
	}{
		{"installed", installed_columns(strongbox.COL_LIST_DEFAULT), stretch{core.ITEM_FIELD_DESC, 20, 100}},
		{"search", search_columns(), stretch{core.ITEM_FIELD_DESC, 30, 100}},
		{"files", files_columns(), stretch{core.ITEM_FIELD_NAME, 30, 0}},
	}
	for _, c := range cases {
		assert.NoError(t, ui.ValidateColumns(c.given), c.tab)
		actual := []stretch{}
		for _, col := range c.given {
			if col.Stretch {
				actual = append(actual, stretch{col.Title, col.MinWidth, col.MaxWidth})
			}
		}
		assert.Equal(t, []stretch{c.expected}, actual, c.tab)
	}
}

// the status is shown unless the user has chosen otherwise.
func Test_installed_columns__status_by_default(t *testing.T) {
	for _, col := range installed_columns(strongbox.COL_LIST_DEFAULT) {
		if col.Title == core.COLUMN_STATUS {
			assert.False(t, col.Hidden)
			return
		}
	}
	t.Fatal("no status column")
}

// a star calls services that exist, and a WoW version gives the names of its patches.
func Test_installed_columns__cells(t *testing.T) {
	known := []string{}
	for _, group := range strongbox.Provider(nil).ServiceList() {
		for _, service := range group.ServiceList {
			known = append(known, service.ID)
		}
	}
	for _, col := range installed_columns(strongbox.COL_LIST_FAT) {
		switch col.Title {
		case "tags":
			assert.Equal(t, strongbox.TAB_LABEL_SEARCH, col.FilterTab)
		case "starred":
			assert.Equal(t, []string{strongbox.SERVICE_ID_STAR_ADDON, strongbox.SERVICE_ID_UNSTAR_ADDON}, col.ServiceIDs)
			assert.Subset(t, known, col.ServiceIDs)
		case "game-version":
			assert.Equal(t, "Midnight", col.TooltipFn(core.Result{Item: strongbox.Addon{GameVersion: "12.0.1"}}))
			assert.Equal(t, "", col.TooltipFn(core.Result{Item: "not an addon"}))
		default:
			assert.Empty(t, col.ServiceIDs, col.Title)
		}
	}
}

// the search tab's columns are those the settings can name, call services that exist, and have the
// filters strongbox declares.
func Test_search_columns(t *testing.T) {
	provider := strongbox.Provider(nil)
	known := []string{}
	for _, group := range provider.ServiceList() {
		for _, service := range group.ServiceList {
			known = append(known, service.ID)
		}
	}
	titles, clickable := []string{}, []string{}
	for _, col := range search_columns() {
		titles = append(titles, col.Title)
		assert.Subset(t, known, col.ServiceIDs)
		if len(col.ServiceIDs) > 0 || col.FilterTab != "" {
			clickable = append(clickable, col.Title)
		}
	}
	assert.Equal(t, strongbox.SEARCH_COL_LIST, titles)
	assert.Equal(t, []string{"starred", "install", "tags"}, clickable)
	for _, parts := range provider.Tabs() {
		for _, filter := range parts.FilterList {
			assert.Contains(t, titles, filter.Column)
		}
	}
}

// the installed tab's columns keep their widths whichever columns are shown.
func Test_installed_columns(t *testing.T) {
	given := []string{"name", "installed-version"}
	actual := installed_columns(given)
	shown := []string{}
	widths := map[string]int{}
	for _, col := range actual {
		if !col.Hidden {
			shown = append(shown, col.Title)
		}
		widths[col.Title] = col.MaxWidth
	}
	assert.Equal(t, []string{core.ITEM_FIELD_NAME, "installed-version"}, shown)
	assert.Equal(t, 30, widths[core.ITEM_FIELD_NAME])
	assert.Equal(t, 25, widths["installed-version"])
	assert.Equal(t, 100, widths[core.ITEM_FIELD_DESC], "a hidden column keeps its width")
}

// reads `option` of the column titled `title` in the tab `tab_title`.
func column_option(gui *ui.GUIUI, tab_title, title, option string) string {
	var out string
	gui.TkSync(func() { out = gui.GetTab(tab_title).ColumnOption(title, option) })
	return out
}

// reads the width in pixels of the column titled `title` in the tab `tab_title`.
func column_width(gui *ui.GUIUI, tab_title, title string) int {
	var width int
	gui.TkSync(func() { width = gui.GetTab(tab_title).ColumnWidth(title) })
	return width
}

// reads the width in pixels of the blank space after the last column in the tab `tab_title`.
func blank_width(gui *ui.GUIUI, tab_title string) int {
	var width int
	gui.TkSync(func() { width = gui.GetTab(tab_title).BlankWidth() })
	return width
}

// asks for the main window to be `width` pixels wide and returns true once it is.
// returns false when the window does not take that width: a window manager can keep a
// window's size.
func request_window_width(gui *ui.GUIUI, width int) bool {
	gui.TkSync(func() { tk.MainInterp().UnsafeEval(fmt.Sprintf("wm geometry . %dx600", width)) })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var out int
		gui.TkSync(func() { out, _ = tk.MainInterp().UnsafeEvalAsInt("winfo width .") })
		if out == width {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// checks the installed tab fills its width, with the columns of `selected_columns`, then
// without the description, then in a narrow window. the tab's columns are restored after.
func installed_tab_fitting(t *testing.T, gui *ui.GUIUI, selected_columns []string) {
	installed := strongbox.TAB_LABEL_INSTALLED
	tab := gui.GetTab(installed)
	gui.SetActiveTab(installed)
	gui.Show()
	var geometry string
	gui.TkSync(func() { geometry, _ = tk.MainInterp().UnsafeEvalAsString("wm geometry .") })
	defer gui.TkSync(func() { tk.MainInterp().UnsafeEval("wm geometry . " + geometry) })
	request_window_width(gui, 1000)
	defer tab.SetColumnAttrs(installed_columns(selected_columns))

	// wide enough for the columns at their widths, plus blank space for the description
	if blank := blank_width(gui, installed); blank < 100 {
		var window_width int
		gui.TkSync(func() { window_width, _ = tk.MainInterp().UnsafeEvalAsInt("winfo width .") })
		request_window_width(gui, window_width-blank+100)
	}
	if blank := blank_width(gui, installed); blank < 0 {
		t.Skipf("the window is %dpx too narrow for the columns", -blank)
	}

	is_filled := func() bool { return blank_width(gui, installed) == 0 }
	require.Eventually(t, is_filled, 5*time.Second, 20*time.Millisecond, "the description fills the table")
	assert.Equal(t, "1", column_option(gui, installed, core.ITEM_FIELD_DESC, "-stretchable"))

	without_desc := slices.DeleteFunc(slices.Clone(selected_columns), func(name string) bool { return name == "description" })
	column_list := installed_columns(without_desc)
	last_shown := ""
	for _, col := range column_list {
		if !col.Hidden {
			last_shown = col.Title
		}
	}
	require.NotEmpty(t, last_shown, "a column is shown without the description")
	tab.SetColumnAttrs(column_list)
	assert.Eventually(t, is_filled, 5*time.Second, 20*time.Millisecond, "the last shown column fills the table")
	assert.Equal(t, "1", column_option(gui, installed, last_shown, "-stretchable"), "the last shown column stretches")

	tab.SetColumnAttrs(installed_columns(selected_columns))
	require.Eventually(t, is_filled, 5*time.Second, 20*time.Millisecond)
	name_width := column_width(gui, installed, core.ITEM_FIELD_NAME)
	version_width := column_width(gui, installed, "combined-version")
	desc_width := column_width(gui, installed, core.ITEM_FIELD_DESC)
	if !request_window_width(gui, 300) {
		t.Skip("the window manager kept the window's width")
	}
	assert.Eventually(t, func() bool { return blank_width(gui, installed) < 0 }, 5*time.Second, 20*time.Millisecond, "the columns are wider than the table")
	assert.Equal(t, name_width, column_width(gui, installed, core.ITEM_FIELD_NAME), "the name keeps its width")
	assert.Equal(t, version_width, column_width(gui, installed, "combined-version"), "the version keeps its width")
	assert.Less(t, column_width(gui, installed, core.ITEM_FIELD_DESC), desc_width, "the description gives up its width")
}
