package ui

import (
	"bw/core"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// a row whose version is sorted by `VersionSort` when it is set.
type sorting_item struct {
	fitting_item
	VersionSort string
}

func (item sorting_item) ItemSortMap() map[string]string {
	return map[string]string{"version": item.VersionSort}
}

var _ core.SortableItem = sorting_item{}

func Test_cell_value(t *testing.T) {
	cases := []struct {
		label    string
		text     string
		sort     string
		sortable bool
		expected string
	}{
		{"plain column", "a", "", false, "a"},
		{"plain column, text holds the separator", "a\x1fb", "", false, "a\x1fb"},
		{"sort value", "23", "0023", true, "0023\x1f23"},
		{"no sort value", "23", "", true, "23"},
		{"blank", "", "", true, ""},
		{"text holds the separator", "a\x1fb", "", true, "ab\x1fa\x1fb"},
		{"sort value holds the separator", "a", "1\x1f2", true, "12\x1fa"},
	}
	for _, c := range cases {
		actual := cell_value(c.text, c.sort, c.sortable)
		assert.Equal(t, c.expected, actual, c.label)
		if c.sortable {
			assert.Equal(t, c.text, cell_text(actual), c.label)
		}
	}
}

// adds a tab titled `minor` with a row per item in `item_list`, with the IDs "<minor>-0",
// "<minor>-1" and so on.
func sorting_tab(t *testing.T, app *core.App, gui *GUIUI, minor string, item_list ...core.ItemInfo) *GUITab {
	t.Helper()
	ns := core.MakeNS(fitting_ns_major, minor, "item")
	gui.AddTab(minor, func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab(minor)
	tab.SetColumnAttrs(fitting_columns())
	for i, item := range item_list {
		app.AddReplaceResults(core.MakeResult(ns, item, fmt.Sprintf("%s-%d", minor, i))).Wait()
	}
	gui.WaitForIdle()
	return tab
}

// sorts `tab` by the column titled `column`, ascending, and returns the text shown in that
// column, top to bottom.
func sort_by(t *testing.T, gui *GUIUI, tab *GUITab, column string) []string {
	t.Helper()
	var shown []string
	var sort_err, read_err error // checked after, as a test must not be stopped on the Tk thread
	gui.TkSync(func() {
		sort_err = tab.SortByColumn(column)
		shown, read_err = tab.ColumnText(column)
	})
	require.NoError(t, sort_err)
	require.NoError(t, read_err)
	return shown
}

func sorting_subtests(t *testing.T, app *core.App, gui *GUIUI) {
	row := func(version, version_sort string) sorting_item {
		return sorting_item{fitting_item{Name: "name of " + version, Version: version, Desc: "d"}, version_sort}
	}

	t.Run("numbers sort by value", func(t *testing.T) {
		tab := sorting_tab(t, app, gui, "sort-numbers",
			row("11816", core.SortableInt(11816)), row("23", core.SortableInt(23)), row("2824", core.SortableInt(2824)))
		assert.Equal(t, []string{"23", "2824", "11816"}, sort_by(t, gui, tab, "version"))
	})

	t.Run("text sorts by a value it does not show", func(t *testing.T) {
		tab := sorting_tab(t, app, gui, "sort-dates", row("3 weeks ago", "2026-02"), row("1 month ago", "2026-01"))
		assert.Equal(t, []string{"1 month ago", "3 weeks ago"}, sort_by(t, gui, tab, "version"))
		tab.SetSearchFilter(func(text string, cells map[string]string) bool { return cells["version"] == text })
		gui.TkSync(func() {
			assert.Equal(t, "3 weeks ago", tab.RowCell("sort-dates-0", "version"))
			tab.ApplySearchFilter("2026-02")
			assert.Equal(t, "1", tab.RowOption("sort-dates-0", "-hide"), "a sort value is not searched")
			tab.ApplySearchFilter("3 weeks ago")
			assert.Equal(t, "0", tab.RowOption("sort-dates-0", "-hide"))
		})
	})

	t.Run("blank cells sort first", func(t *testing.T) {
		tab := sorting_tab(t, app, gui, "sort-blanks", row("5", core.SortableInt(5)), row("", ""), row("0", core.SortableInt(0)))
		assert.Equal(t, []string{"", "0", "5"}, sort_by(t, gui, tab, "version"))
	})

	t.Run("an updated row sorts by its new value", func(t *testing.T) {
		tab := sorting_tab(t, app, gui, "sort-update", row("5", core.SortableInt(5)), row("40", core.SortableInt(40)))
		app.UpdateResult("sort-update-0", func(r core.Result) core.Result {
			r.Item = row("300", core.SortableInt(300))
			return r
		}).Wait()
		gui.WaitForIdle()
		assert.Equal(t, []string{"40", "300"}, sort_by(t, gui, tab, "version"))
	})

	t.Run("text holding the separator is shown unchanged", func(t *testing.T) {
		given := "a\x1fb"
		// the first row arrives before the column has any sort value
		tab := sorting_tab(t, app, gui, "sort-separator",
			fitting_item{Name: "plain", Version: given}, row("5", core.SortableInt(5)), fitting_item{Name: "plain", Version: given})
		assert.ElementsMatch(t, []string{given, "5", given}, sort_by(t, gui, tab, "version"))
	})

	t.Run("a sort value does not widen its column", func(t *testing.T) {
		plain := sorting_tab(t, app, gui, "sort-width-plain", fitting_item{Name: "n", Version: "5"})
		sorted := sorting_tab(t, app, gui, "sort-width", row("5", core.SortableInt(5)))
		requested := func(tab *GUITab) int { return measure_table(t, gui, tab).column(t, "version").requested }
		assert.Equal(t, requested(plain), requested(sorted))
	})
}

// a catalogue addon's worth of cells, with or without sort values.
type benchmark_item struct {
	fitting_item
}

func (item benchmark_item) ItemSortMap() map[string]string {
	return map[string]string{"version": "000" + item.Version}
}

// shows and sorts as many rows as the short catalogue has, with and without sort values:
//
//	go test -run ^$ -bench add_rows ./ui
func Benchmark_add_rows(b *testing.B) {
	if os.Getenv("DISPLAY") == "" {
		b.Skip("no X display, run under xvfb-run")
	}
	const num_rows = 6126

	app := core.Start()
	app.SetDataDir(b.TempDir())
	defer app.Stop()
	var wg sync.WaitGroup
	gui := MakeGUI(app, &wg)
	app.AddObserver(gui)
	gui.Start().Wait()
	defer gui.Stop()

	tab_num := 0
	for _, sortable := range []bool{false, true} {
		b.Run(fmt.Sprintf("sort-values=%v", sortable), func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				tab_num++
				ns := core.MakeNS(fitting_ns_major, fmt.Sprintf("bench-%d", tab_num), "item")
				gui.AddTab(ns.Minor, func(r core.Result) bool { return r.NS == ns })
				tab := gui.GetTab(ns.Minor)
				tab.SetColumnAttrs(fitting_columns())
				result_list := []core.Result{}
				for i := range num_rows {
					var item core.ItemInfo = fitting_item{Name: fmt.Sprintf("addon-%d", i), Version: strconv.Itoa(i), Desc: long_desc}
					if sortable {
						item = benchmark_item{item.(fitting_item)}
					}
					result_list = append(result_list, core.MakeResult(ns, item, fmt.Sprintf("bench-%d-%d", tab_num, i)))
				}
				b.StartTimer()

				app.AddReplaceResults(result_list...).Wait()
				gui.WaitForIdle()
				b.StopTimer()
				start := time.Now()
				gui.TkSync(func() { tab.SortByColumn("version") })
				b.ReportMetric(float64(time.Since(start).Milliseconds()), "sort-ms")
				b.StartTimer()
			}
		})
	}
}
