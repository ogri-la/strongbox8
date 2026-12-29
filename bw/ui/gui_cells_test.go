package ui

import (
	"bw/core"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

func Test_status_symbols(t *testing.T) {
	update := core.StatusMark{Symbol: "↦", Text: "1.3 available"}
	cases := []struct {
		label          string
		count          core.LogCount
		status         row_status
		symbols, words string
	}{
		{"nothing known", core.LogCount{Info: 3}, row_status{}, "", ""},
		{"no problems", core.LogCount{Info: 3}, row_status{known: true}, "✔", "no problems"},
		{"a mark", core.LogCount{}, row_status{true, []core.StatusMark{update}}, "✔ ↦", "no problems, 1.3 available"},
		{"problems", core.LogCount{Error: 1, Warn: 2}, row_status{}, "✖ 1 ⚠ 2", "1 error, 2 warnings"},
		{"problems and marks", core.LogCount{Warn: 1}, row_status{true, []core.StatusMark{{Symbol: "⚪", Text: "ignored"}, update}}, "⚠ 1 ⚪ ↦", "1 warning, ignored, 1.3 available"},
	}
	for _, c := range cases {
		assert.Equal(t, c.symbols, status_symbols(c.count, c.status), c.label)
		assert.Equal(t, c.words, status_words(c.count, c.status), c.label)
	}
}

func Test_status_sort_value(t *testing.T) {
	expected := []string{
		status_sort_value(core.LogCount{Error: 2}, row_status{}),
		status_sort_value(core.LogCount{Error: 1, Warn: core.LOG_MAX - 1}, row_status{}),
		status_sort_value(core.LogCount{Error: 1}, row_status{known: true}),
		status_sort_value(core.LogCount{Warn: 2}, row_status{}),
		status_sort_value(core.LogCount{Warn: 1}, row_status{known: true}),
		status_sort_value(core.LogCount{Info: 9}, row_status{known: true}),
		status_sort_value(core.LogCount{}, row_status{}),
	}
	assert.True(t, slices.IsSorted(expected), expected)
	assert.Equal(t, len(expected), len(slices.Compact(slices.Clone(expected))))
}

func Test_progress_words(t *testing.T) {
	assert.Equal(t, "updating, waiting", progress_words(core.JobInfo{Name: "updating"}))
	assert.Equal(t, "updating, 40%", progress_words(core.JobInfo{Name: "updating", Done: 4, Total: 10}))
	assert.Equal(t, "updating", progress_words(core.JobInfo{Name: "updating", Done: 4}))
}

// an item that is on or off.
type switch_item struct {
	named_item
	On    bool
	Stuck bool // neither service applies
}

func (si switch_item) ItemKeys() []string { return []string{core.ITEM_FIELD_NAME, "switch"} }
func (si switch_item) ItemMap() map[string]string {
	return map[string]string{core.ITEM_FIELD_NAME: si.Name, "switch": map[bool]string{true: "★", false: "☆"}[si.On]}
}

// moves the pointer over the cell of the row for `id` in the column titled `title`.
func point_at_cell(t *testing.T, gui *GUIUI, tab *GUITab, id string, title string) {
	t.Helper()
	position := ""
	gui.TkSync(func() {
		w, cell := tab.table_widj.Tablelist.Id(), fmt.Sprintf("%s,%d", tab.ItemFkeyIndex[id], tab.column_index(title))
		position, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(
			"update; lassign [%[1]s cellbbox %[2]s] x y; list [expr {[winfo rootx %[1]s] + $x + 12}] [expr {[winfo rooty %[1]s] + $y + 10}]", w, cell))
	})
	use_pointer(t, append([]string{"mousemove"}, strings.Fields(position)...)...)
}

// part of `Test_gui_live`, see there.
func check_cells(t *testing.T, gui *GUIUI) {
	app := gui.App()
	const name_col = core.ITEM_FIELD_NAME
	const status_col = core.COLUMN_STATUS
	prev := slog.Default()
	defer slog.SetDefault(prev)
	slog.SetDefault(slog.New(app.LogHandler(slog.DiscardHandler)))

	ns := core.MakeNS("test", "cells", "item")
	set := func(id string, on bool) core.Service {
		return core.Service{ID: id, Label: id,
			Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{{ID: "selected", FromSelection: true}}},
			Accepts:   &core.Accepts{Types: []reflect.Type{reflect.TypeFor[switch_item]()}},
			Applicable: func(_ *core.App, selected []core.Result) bool {
				return slices.ContainsFunc(selected, func(r core.Result) bool {
					item := r.Item.(switch_item)
					return !item.Stuck && item.On != on
				})
			},
			Fn: func(app *core.App, args core.ServiceFnArgs) core.ServiceResult {
				app.UpdateResult(args.ArgList[0].Val.(*core.Result).ID, func(r core.Result) core.Result {
					item := r.Item.(switch_item)
					item.On = on
					r.Item = item
					return r
				}).Wait()
				return core.ServiceResult{}
			}}
	}
	app.RegisterService(core.ServiceGroup{NS: ns, ServiceList: []core.Service{set("switch-on", true), set("switch-off", false)}})
	app.TypeMap = core.DeriveTypeMap(app.ServiceGroupList)

	gui.AddTab("cells", func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab("cells")
	tab.SetStatus(func(r core.Result) ([]core.StatusMark, bool) {
		item := r.Item.(switch_item)
		if item.Stuck {
			return []core.StatusMark{{Symbol: "⚪", Text: "stuck"}}, true
		}
		return nil, item.On
	})
	tab.SetColumnAttrs([]UIColumn{
		{Title: name_col, TooltipFn: func(r core.Result) string {
			if r.ID == "cell-c" {
				return ""
			}
			return "this is " + r.ID
		}},
		{Title: "switch", ServiceIDs: []string{"switch-on", "switch-off"}},
		{Title: status_col},
	})
	tab.SetSearchFilter(func(text string, row map[string]string) bool { return strings.Contains(row[name_col], text) })
	item := func(id string, on bool, stuck bool) core.Result {
		return core.MakeResult(ns, switch_item{named_item{"item " + id}, on, stuck}, id)
	}
	app.AddReplaceResults(item("cell-a", true, false), item("cell-b", false, false), item("cell-c", false, true), item("cell-d", false, false)).Wait()
	pointer := os_has_pointer(gui)
	gui.SetActiveTab("cells")
	gui.WaitForIdle()

	is_on := func(id string) bool { gui.WaitForIdle(); return app.GetResult(id).Item.(switch_item).On }
	cell := func(id string, title string) (out string) {
		gui.WaitForIdle()
		gui.TkSync(func() { out = tab.RowCell(id, title) })
		return out
	}
	selected := func() (out []string) {
		gui.TkSync(func() {
			for _, row := range tab.table_widj.CurSelection3() {
				out = append(out, tab.FkeyItemIndex[tab.table_widj.GetFullKeys2(fmt.Sprint(row))])
			}
		})
		return out
	}
	click := func(id string, title string) { point_at_cell(t, gui, tab, id, title); use_pointer(t, "click", "1") }

	t.Run("a click calls the first service that applies", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		click("cell-b", "switch")
		assert.True(t, is_on("cell-b"))
		assert.Equal(t, "★", cell("cell-b", "switch"))
		time.Sleep(400 * time.Millisecond) // not a double click
		click("cell-b", "switch")
		assert.False(t, is_on("cell-b"))
		click("cell-c", "switch") // none applies
		assert.False(t, is_on("cell-c"))
		click("cell-a", name_col) // a column without services
		assert.True(t, is_on("cell-a"))
	})

	t.Run("a click acts on its own row only", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		gui.TkSync(func() {
			tab.table_widj.SelectionClearRange("0", "end")
			tab.table_widj.SelectionSet(tab.ItemFkeyIndex["cell-a"])
			tab.table_widj.SelectionSet(tab.ItemFkeyIndex["cell-b"])
		})
		click("cell-d", "switch")
		assert.True(t, is_on("cell-d"))
		assert.True(t, is_on("cell-a"))
		assert.False(t, is_on("cell-b"))
	})

	t.Run("a click that selects or is released elsewhere only selects", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		for _, key := range []string{"Shift_L", "Control_L"} {
			point_at_cell(t, gui, tab, "cell-b", "switch")
			use_pointer(t, "keydown", key, "click", "1", "keyup", key)
			assert.False(t, is_on("cell-b"), key)
		}
		point_at_cell(t, gui, tab, "cell-b", "switch")
		use_pointer(t, "mousedown", "1")
		point_at_cell(t, gui, tab, "cell-c", "switch")
		use_pointer(t, "mouseup", "1")
		assert.False(t, is_on("cell-b"))
	})

	t.Run("the arrow that expands a row is not part of its cell", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		child := item("cell-b/1", false, false)
		child.ParentID = "cell-b"
		app.AddReplaceResults(child).Wait()
		tab.ApplyLayout(TableLayout{Columns: []string{"switch", name_col, status_col}})
		gui.WaitForIdle()
		position := ""
		gui.TkSync(func() {
			position, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(
				"update; set l [%s bodypath].ind_%s,0; list [expr {[winfo rootx $l] + [winfo width $l] - 6}] [expr {[winfo rooty $l] + [winfo height $l]/2}]",
				tab.table_widj.Tablelist.Id(), tab.ItemFkeyIndex["cell-b"]))
		})
		use_pointer(t, append([]string{"mousemove"}, strings.Fields(position)...)...)
		use_pointer(t, "click", "1")
		assert.False(t, is_on("cell-b"))
		gui.TkSync(func() { assert.True(t, tab.RowExpanded("cell-b")) })
		app.RemoveResult("cell-b/1").Wait()
		tab.ApplyLayout(TableLayout{Columns: []string{name_col, "switch", status_col}})
	})

	t.Run("status", func(t *testing.T) {
		assert.Equal(t, []string{"✔", "", "✔ ⚪"}, []string{cell("cell-a", status_col), cell("cell-b", status_col), cell("cell-c", status_col)})
		slog.Warn("w", core.About("cell-b"))
		slog.Error("e", core.About("cell-c"))
		assert.Equal(t, []string{"✔", "⚠ 1", "✖ 1 ⚪"}, []string{cell("cell-a", status_col), cell("cell-b", status_col), cell("cell-c", status_col)})
		tab.ApplyLayout(TableLayout{Columns: []string{name_col, "switch", status_col}, Sort: []SortColumn{{Column: status_col}}})
		names := func() (out []string) {
			gui.WaitForIdle()
			gui.TkSync(func() { out, _ = tab.ColumnText(name_col) })
			return out
		}
		assert.Equal(t, []string{"item cell-c", "item cell-b", "item cell-a", "item cell-d"}, names())
		slog.Error("e", core.About("cell-a"))
		slog.Error("e2", core.About("cell-a"))
		assert.Equal(t, []string{"item cell-a", "item cell-c", "item cell-b", "item cell-d"}, names())
		gui.TkSync(func() {
			assert.Equal(t, "1 error, stuck", tab.tooltip_text(cell_ref{tab.ItemFkeyIndex["cell-c"], status_col}))
		})
		if pointer {
			click("cell-c", status_col)
			gui.WaitForIdle()
			gui.TkSync(func() { assert.Equal(t, "cell-c", tab.properties_id); assert.NotNil(t, tab.properties) })
			tab.CloseProperties()
		}
	})

	t.Run("a cell explains itself", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		tip := func() (text string) {
			time.Sleep(550 * time.Millisecond)
			gui.TkSync(func() {
				text, _ = tk.MainInterp().UnsafeEvalAsString("update; expr {[winfo exists .bw_tooltip] ? [.bw_tooltip.text cget -text] : {none}}")
			})
			return text
		}
		point_at_cell(t, gui, tab, "cell-a", name_col)
		assert.Equal(t, "this is cell-a", tip())
		point_at_cell(t, gui, tab, "cell-b", name_col)
		assert.Equal(t, "this is cell-b", tip())
		point_at_cell(t, gui, tab, "cell-c", name_col)
		assert.Equal(t, "none", tip())
		point_at_cell(t, gui, tab, "cell-d", name_col)
		assert.Equal(t, "this is cell-d", tip())
		app.RemoveResult("cell-d").Wait()
		gui.WaitForIdle()
		gui.TkSync(func() {
			exists, _ := tk.MainInterp().UnsafeEvalAsBool("winfo exists .bw_tooltip")
			assert.False(t, exists, "its row is gone")
		})
		point_at_cell(t, gui, tab, "cell-a", name_col)
		assert.Equal(t, "this is cell-a", tip())
		use_pointer(t, "mousemove", "2", "2")
		assert.Equal(t, "none", tip())
		before := len(app.Log())
		point_at_heading(t, gui, tab, name_col, 0)
		assert.Equal(t, "none", tip())
		assert.Len(t, app.Log(), before, "a heading is not a cell")
	})

	t.Run("a tooltip stays on the screen and off the pointer", func(t *testing.T) {
		place := func(x, y int) (out string) {
			gui.TkSync(func() {
				out, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("::bw::tooltip::place_at %d %d 200 40 1280 900", x, y))
			})
			return out
		}
		assert.Equal(t, "112 118", place(100, 100))
		assert.Equal(t, "1080 118", place(1270, 100))
		assert.Equal(t, "112 844", place(100, 890))
	})

	t.Run("progress", func(t *testing.T) {
		progress := func() (out map[string]int) {
			gui.WaitForServices()
			app.Flush()
			assert.Eventually(t, gui.jobs_caught_up, time.Second, 2*time.Millisecond)
			gui.TkSync(func() { out = tab.Progress() })
			return out
		}
		bar := func(id string, option string) (out string) {
			gui.TkSync(func() {
				w := tab.table_widj.Tablelist.Id()
				out, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("[%s windowpath %s,%d] cget %s", w, tab.ItemFkeyIndex[id], tab.column_index(status_col), option))
			})
			return out
		}
		tab.ApplyLayout(TableLayout{Columns: []string{name_col, "switch", status_col}, Sort: []SortColumn{{Column: name_col}}})
		job := app.StartItemJob("cell-b", "updating")
		assert.Equal(t, map[string]int{"cell-b": 0}, progress())
		assert.Equal(t, "idle", gui.StatusText(), "a job about a row is not in the status bar")

		job.SetProgress(50, 100)
		tab.ApplyLayout(TableLayout{Columns: []string{name_col, "switch", status_col}, Sort: []SortColumn{{Column: name_col, Descending: true}}})
		gui.TkSync(func() { tab.ApplySearchFilter("item cell-a"); tab.ApplySearchFilter("") })
		app.UpdateResult("cell-b", func(r core.Result) core.Result { r.Tags.Add(core.TAG_BUSY); return r }).Wait()
		app.AddReplaceResults(item("cell-b", true, false)).Wait()
		assert.Equal(t, map[string]int{"cell-b": 50}, progress())
		assert.Equal(t, []string{"50", "determinate"}, []string{strings.TrimSuffix(bar("cell-b", "-value"), ".0"), bar("cell-b", "-mode")})
		gui.TkSync(func() { assert.Equal(t, "", tab.RowCell("cell-b", status_col)) })

		job.SetProgress(60, 0)
		assert.Equal(t, map[string]int{"cell-b": -1}, progress())
		assert.Equal(t, "indeterminate", bar("cell-b", "-mode"))

		if pointer {
			point_at_cell(t, gui, tab, "cell-b", status_col)
			use_pointer(t, "click", "1")
			assert.Equal(t, []string{"cell-b"}, selected())
			tab.CloseProperties()
			opened := 0
			gui.PopupMenu = func(*tk.Menu, int, int) { opened++ }
			point_at_cell(t, gui, tab, "cell-b", status_col)
			use_pointer(t, "click", "3")
			assert.Eventually(t, func() bool { n := 0; gui.TkSync(func() { n = opened }); return n == 1 }, time.Second, 5*time.Millisecond)
			gui.PopupMenu = popup_menu
		}

		job.Finish()
		assert.Equal(t, map[string]int{}, progress())
		assert.Equal(t, "", bar("cell-b", "-value"))
		assert.Equal(t, "⚠ 1", cell("cell-b", status_col))
	})
}

// 100 rows downloading together, each through every percentage. reports the longest the Tk thread kept
// anything else waiting, such as scrolling.
func Benchmark_progress(b *testing.B) {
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

	gui.AddTab("progress", func(core.Result) bool { return true })
	tab := gui.GetTab("progress")
	tab.SetColumnAttrs([]UIColumn{{Title: core.ITEM_FIELD_NAME}, {Title: core.COLUMN_STATUS}})
	gui.Show()
	result_list := fitting_results("progress", 100, "")
	app.AddReplaceResults(result_list...).Wait()
	gui.WaitForIdle()

	longest := time.Duration(0)
	for b.Loop() {
		var jobs sync.WaitGroup
		for _, r := range result_list {
			jobs.Go(func() {
				job := app.StartItemJob(r.ID, "updating")
				defer job.Finish()
				for i := range 101 {
					job.SetProgress(i, 100)
					time.Sleep(10 * time.Millisecond)
				}
			})
		}
		done := make(chan struct{})
		go func() { jobs.Wait(); close(done) }()
		for running := true; running; {
			started := time.Now()
			gui.TkSync(func() { tk.MainInterp().UnsafeEval(tab.table_widj.Tablelist.Id() + " yview scroll 1 units") })
			longest = max(longest, time.Since(started))
			select {
			case <-done:
				running = false
			case <-time.After(5 * time.Millisecond):
			}
		}
		gui.WaitForIdle()
	}
	b.ReportMetric(float64(longest.Milliseconds()), "ms-longest-wait")
}
