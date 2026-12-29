package ui

import (
	"bw/core"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

func Test_roll_up_counts(t *testing.T) {
	parent := map[string]string{"a/1/2": "a/1", "a/1": "a", "loop": "loop"}
	given := map[string]core.LogCount{"a/1/2": {Warn: 1}, "a/1": {Error: 1}, "b": {Warn: 2}, "": {Warn: 5}, "loop": {Warn: 1}}
	expected := map[string]core.LogCount{
		"a/1/2": {Warn: 1},
		"a/1":   {Warn: 1, Error: 1},
		"a":     {Warn: 1, Error: 1},
		"b":     {Warn: 2},
		"loop":  {Warn: 1},
	}
	assert.Equal(t, expected, roll_up_counts(given, func(id string) string { return parent[id] }))
}

func Test_log_filter(t *testing.T) {
	row := func(level string, item_id string, message string) map[string]string {
		return map[string]string{log_col_level: level, log_col_item_id: item_id, log_col_message: message, log_col_about: "Every Addon"}
	}
	about_a := mapset.NewSet("a")
	for _, given := range []struct {
		view     log_view
		input    string
		row      map[string]string
		expected bool
	}{
		{log_view{level: slog.LevelDebug}, "", row("debug", "", "x"), true},
		{log_view{level: slog.LevelWarn}, "", row("info", "", "x"), false},
		{log_view{level: slog.LevelWarn}, "", row("warn", "", "x"), true},
		{log_view{level: slog.LevelWarn}, "", row("error", "", "x"), true},
		{log_view{level: slog.LevelError}, "", row("warn", "", "x"), false},
		{log_view{level: slog.LevelDebug, item_id: about_a}, "", row("info", "a", "x"), true},
		{log_view{level: slog.LevelDebug, item_id: about_a}, "", row("info", "b", "x"), false},
		{log_view{level: slog.LevelDebug, item_id: about_a}, "", row("info", "", "x"), false},
		{log_view{level: slog.LevelDebug}, " FAILED ", row("info", "a", "it failed"), true},
		{log_view{level: slog.LevelDebug}, "every", row("info", "a", "it failed"), true},
		{log_view{level: slog.LevelDebug}, "nope", row("info", "a", "it failed"), false},
	} {
		assert.Equal(t, given.expected, log_filter(given.view)(given.input, given.row), given)
	}
}

func Test_log_level_labels(t *testing.T) {
	item := func(level slog.Level, id string) core.LogItem {
		return core.LogItem{Level: level, Meta: core.LogMeta{ItemID: id}}
	}
	given := []core.LogItem{item(slog.LevelInfo, "a"), item(slog.LevelWarn, "a"), item(slog.LevelWarn, "b"), item(slog.LevelError, "b")}
	assert.Equal(t, []string{"all (4)", "warnings (3)", "errors (1)"}, log_level_labels(given, log_view{}))
	assert.Equal(t, []string{"all (2)", "warnings (1)", "errors (0)"}, log_level_labels(given, log_view{item_id: mapset.NewSet("a")}))
}

func Test_IsDrawMessage(t *testing.T) {
	var actual []bool
	logger := slog.New(record_func(func(r slog.Record) { actual = append(actual, IsDrawMessage(r)) }))
	logger.Debug("from this package")
	logger.Info("from this package")
	logger.Debug(TK_SCRIPT_MESSAGE)
	assert.Equal(t, []bool{true, false, true}, actual)
	assert.False(t, IsDrawMessage(slog.Record{Level: slog.LevelDebug, Message: "from nowhere"}))
}

// a `slog.Handler` calling itself with each record.
type record_func func(slog.Record)

func (rf record_func) Enabled(context.Context, slog.Level) bool { return true }
func (rf record_func) Handle(_ context.Context, r slog.Record) error {
	rf(r)
	return nil
}
func (rf record_func) WithAttrs([]slog.Attr) slog.Handler { return rf }
func (rf record_func) WithGroup(string) slog.Handler      { return rf }

// an item with a name, for a table with a warnings column.
type named_item struct{ Name string }

func (ni named_item) ItemKeys() []string { return []string{core.ITEM_FIELD_NAME} }
func (ni named_item) ItemMap() map[string]string {
	return map[string]string{core.ITEM_FIELD_NAME: ni.Name}
}
func (ni named_item) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}
func (ni named_item) ItemChildren(*core.App) []core.Result { return nil }

// part of `Test_gui_live`, see there.
func check_log(t *testing.T, gui *GUIUI) {
	app := gui.App()
	prev := slog.Default()
	defer slog.SetDefault(prev)
	slog.SetDefault(slog.New(app.LogHandler(slog.DiscardHandler)))

	ns := core.MakeNS("test", "log", "item")
	gui.AddTab("counted", func(r core.Result) bool { return r.NS == ns })
	counted := gui.GetTab("counted")
	counted.SetColumnAttrs([]UIColumn{{Title: core.ITEM_FIELD_NAME}, {Title: core.COLUMN_STATUS}})
	gui.AddLogTab("log")
	log_tab := gui.GetTab("log")

	result := func(id string, parent_id string) core.Result {
		r := core.MakeResult(ns, named_item{"name of " + id}, id)
		r.ParentID = parent_id
		return r
	}
	shown := func() []string { // the messages shown, from the top
		gui.WaitForIdle()
		out := []string{}
		gui.TkSync(func() {
			for _, fkey := range log_tab.table_widj.Tablelist.GetFullKeys("0", "end") {
				if log_tab.hidden_rows.Contains(fkey) {
					continue
				}
				out = append(out, log_tab.row_cells[fkey][log_col_message])
			}
		})
		return out
	}
	warnings := func(id string) string {
		gui.WaitForIdle()
		actual := ""
		gui.TkSync(func() { actual = counted.RowCell(id, core.COLUMN_STATUS) })
		return actual
	}
	on_tk := func(fn func()) { gui.TkSync(fn) }

	app.AddReplaceResults(result("a", ""), result("b", ""), result("a/1", "a"), result("a/1/2", "a/1")).Wait()

	t.Run("messages are listed newest first", func(t *testing.T) {
		slog.Info("one")
		slog.Warn("two", core.About("a/1/2"), "status", 500)
		slog.Warn("three", core.About("b"))
		slog.Error("four", core.About("a"))
		assert.Equal(t, []string{"four", "three", "two", "one"}, shown())
		on_tk(func() {
			ids := map[string]string{}
			for _, item := range app.Log() {
				ids[item.Message] = log_row_id(item)
			}
			assert.Equal(t, "application", log_tab.RowCell(ids["one"], log_col_about))
			assert.Equal(t, "name of a/1/2", log_tab.RowCell(ids["two"], log_col_about))
			assert.Equal(t, "status=500", log_tab.RowCell(ids["two"], log_col_details))
			assert.Equal(t, theme_light.colours[colour_row_error], log_tab.RowOption(ids["four"], "-foreground"))
			assert.Equal(t, theme_light.colours[colour_row_warning], log_tab.RowOption(ids["two"], "-foreground"))
			assert.Equal(t, "", log_tab.RowOption(ids["one"], "-foreground"))
		})
	})

	t.Run("rows count the warnings about them and the rows below", func(t *testing.T) {
		assert.Equal(t, "✖ 1 ⚠ 1", warnings("a"))
		assert.Equal(t, "⚠ 1", warnings("a/1"))
		assert.Equal(t, "⚠ 1", warnings("a/1/2"))
		assert.Equal(t, "⚠ 1", warnings("b"))
		on_tk(func() { assert.Equal(t, "1 error, 2 warnings", gui.mw.log_count.Text()) })
	})

	t.Run("a result replaced under the same ID keeps its count", func(t *testing.T) {
		app.UpdateResult("b", func(r core.Result) core.Result { r.Item = named_item{"new name"}; return r }).Wait()
		assert.Equal(t, "⚠ 1", warnings("b"))
		on_tk(func() { assert.Equal(t, "new name", counted.RowCell("b", core.ITEM_FIELD_NAME)) })
	})

	t.Run("a level can be chosen", func(t *testing.T) {
		choose := func(i int) {
			on_tk(func() { gui.log.radio_list.RadioList()[i].Invoke() })
		}
		gui.SetActiveTab("log")
		gui.Show()
		on_tk(func() {
			// unsafe: the script holds a widget id.
			height, _ := tk.MainInterp().UnsafeEvalAsInt("update idletasks; winfo height " + gui.log.bar.Id())
			wanted, _ := tk.MainInterp().UnsafeEvalAsInt("winfo reqheight " + gui.log.bar.Id())
			assert.Equal(t, wanted, height, "the bar takes no more room than it needs")
		})
		choose(2)
		assert.Equal(t, []string{"four"}, shown())
		slog.Info("five")
		assert.Equal(t, []string{"four"}, shown(), "new messages are filtered too")
		choose(1)
		assert.Equal(t, []string{"four", "three", "two"}, shown())
		choose(0)
		assert.Equal(t, []string{"five", "four", "three", "two", "one"}, shown())
		on_tk(func() { assert.Equal(t, "warnings (3)", gui.log.radio_list.RadioList()[1].Text()) })
	})

	t.Run("the log can be limited to a row and those below it", func(t *testing.T) {
		on_tk(func() { gui.ShowLog([]core.Result{*app.GetResult("a")}) })
		assert.Equal(t, []string{"four", "two"}, shown())
		on_tk(func() {
			assert.Equal(t, "only: name of a", gui.log.limit.Text())
			assert.Equal(t, "warnings (2)", gui.log.radio_list.RadioList()[1].Text())
			assert.Same(t, log_tab, gui.current_tab())
			gui.log.show_all.Invoke()
		})
		assert.Len(t, shown(), 5)

		// a message's own row stands for what it is about
		on_tk(func() {
			for _, item := range app.Log() {
				if item.Message == "three" {
					gui.ShowLog([]core.Result{*gui.row_result(log_row_id(item))})
				}
			}
		})
		assert.Equal(t, []string{"three"}, shown())
		on_tk(func() { gui.log.show_all.Invoke() })
	})

	t.Run("the status bar count opens the log", func(t *testing.T) {
		gui.SetActiveTab("counted")
		on_tk(func() { gui.open_counted_log() })
		assert.Equal(t, []string{"four"}, shown())
		on_tk(func() { assert.Same(t, log_tab, gui.current_tab()) })
		app.RestartLogCounts("a")
		gui.WaitForIdle()
		on_tk(func() {
			assert.Equal(t, "1 warning", gui.mw.log_count.Text())
			gui.open_counted_log()
		})
		assert.Equal(t, []string{"four", "three", "two"}, shown())
		on_tk(func() { gui.set_log_view(log_view{level: slog.LevelDebug}) })
	})

	t.Run("counts restart without the messages going", func(t *testing.T) {
		assert.Equal(t, "", warnings("a"))
		assert.Equal(t, "", warnings("a/1/2"))
		assert.Equal(t, "⚠ 1", warnings("b"))
		assert.Len(t, shown(), 5)
	})

	t.Run("a message may come before the result it is about", func(t *testing.T) {
		slog.Warn("six", core.About("c/1"))
		gui.WaitForIdle()
		app.AddReplaceResults(result("c", ""), result("c/1", "c")).Wait()
		assert.Equal(t, "⚠ 1", warnings("c"))
		on_tk(func() {
			items := app.Log()
			assert.Equal(t, "name of c/1", log_tab.RowCell(log_row_id(items[len(items)-1]), log_col_about))
		})
	})

	t.Run("the oldest rows go with their messages", func(t *testing.T) {
		slog.Warn("a long message", "status", 500)
		gui.WaitForIdle()
		on_tk(func() {
			items := app.Log()
			log_tab.OpenProperties(log_row_id(items[len(items)-1]))
			texts := log_tab.properties.tree.GetCells("0,1", "end,1", tk.TABLELIST_ROW_STATE_ALL)
			assert.Contains(t, texts, "a long message")
			assert.Contains(t, texts, "status=500")
		})
		for i := range core.LOG_MAX {
			slog.Info(fmt.Sprintf("many %d", i))
		}
		actual := shown()
		assert.Len(t, actual, core.LOG_MAX)
		assert.Equal(t, fmt.Sprintf("many %d", core.LOG_MAX-1), actual[0])
		assert.Equal(t, "many 0", actual[len(actual)-1])
		on_tk(func() {
			assert.Len(t, log_tab.row_cells, core.LOG_MAX)
			assert.Equal(t, "This item is gone", log_tab.properties.title.Text())
			log_tab.close_details()
		})
	})

	t.Run("an error drawing the log ends drawing it", func(t *testing.T) {
		before := len(app.Log())
		on_tk(func() {
			gui.log.unnamed["log:broken"] = "b"
			gui.log.result_idx["log:broken"] = core.MakeResult(NS_LOG, log_row{}, "log:broken")
			log_tab.ItemFkeyIndex["log:broken"] = "k999999"
		})
		slog.Info("draw")
		gui.WaitForIdle()
		slog.Info("draw again")
		gui.WaitForIdle()
		assert.Equal(t, before, len(app.Log()))
		errors := 0
		for _, item := range app.Log() {
			if item.Level == slog.LevelError && strings.Contains(item.Message, "the log tab has stopped") {
				errors++
			}
		}
		assert.Equal(t, 1, errors)
	})
}

// logs messages with as many results in state as the full catalogue has:
//
//	go test -run ^$ -bench log ./ui
func Benchmark_log(b *testing.B) {
	if os.Getenv("DISPLAY") == "" {
		b.Skip("no X display, run under xvfb-run")
	}
	app := core.Start()
	app.SetDataDir(b.TempDir())
	defer app.Stop()
	slog.SetDefault(slog.New(app.LogHandler(slog.DiscardHandler)))
	var wg sync.WaitGroup
	gui := MakeGUI(app, &wg)
	app.AddObserver(gui)
	gui.Start().Wait()
	defer gui.Stop()
	gui.AddLogTab("log")
	result_list := []core.Result{}
	for i := range 12_000 {
		result_list = append(result_list, core.MakeResult(core.MakeNS("bench", "log", "item"), named_item{"x"}, fmt.Sprint(i)))
	}
	app.AddReplaceResults(result_list...).Wait()

	for _, num := range []int{core.LOG_MAX, 1} { // the second is with a full log
		b.Run(fmt.Sprintf("messages=%d", num), func(b *testing.B) {
			for b.Loop() {
				for i := range num {
					slog.Warn("failed", core.About(fmt.Sprint(i)), "n", b.N)
				}
				gui.WaitForIdle()
			}
		})
	}
}
