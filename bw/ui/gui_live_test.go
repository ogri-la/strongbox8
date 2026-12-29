package ui

import (
	"bw/core"
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

// returns the form field with the given argdef `id`.
func form_field(t *testing.T, gf *GUIForm, id string) GUIFormField {
	t.Helper()
	for _, field := range gf.Fields {
		if field.argdef.ID == id {
			return field
		}
	}
	t.Fatalf("no form field: %s", id)
	return GUIFormField{}
}

// a single test for the whole live GUI: only one Tk interpreter can run per process.
func Test_gui_live(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display, run under xvfb-run")
	}

	app := core.Start()
	app.SetDataDir(t.TempDir())
	defer app.Stop()

	var wg sync.WaitGroup
	gui := MakeGUI(app, &wg)
	app.AddObserver(gui)
	gui.Start().Wait()
	defer gui.Stop()

	gui.AddTab("everything", func(core.Result) bool { return true })
	tab := gui.GetTab("everything")

	t.Run("the theme editor is loaded only when it is built in", func(t *testing.T) {
		var actual string
		gui.TkSync(func() {
			// unsafe: the script is a constant.
			actual, _ = tk.MainInterp().UnsafeEvalAsString("namespace exists ::theme_editor")
		})
		expected := "0"
		if THEME_EDITOR_BUILT_IN {
			expected = "1"
		}
		assert.Equal(t, expected, actual)
	})

	t.Run("form widgets render, fill and submit", func(t *testing.T) {
		selected := &core.Result{ID: "selected-1"}
		service := core.Service{
			ID:    "widgets",
			Label: "Widgets",
			Fn:    noop_fn,
			Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{
				{ID: "selected", FromSelection: true},
				{ID: "name", Label: "Name", Widget: core.InputWidgetTextField, Default: "bob"},
				{ID: "track", Label: "Track", Widget: core.InputWidgetSelection, Default: "Classic",
					Choice: &core.ArgChoice{ChoiceList: []any{"retail", "classic"}, Exclusivity: core.ArgChoiceExclusive,
						LabelFn: func(v any) string { return map[string]string{"retail": "Retail", "classic": "Classic"}[v.(string)] }}},
				{ID: "tags", Label: "Tags", Widget: core.InputWidgetMultiSelection,
					Choice: &core.ArgChoice{ChoiceList: []any{"a", "b", "c"}, Exclusivity: core.ArgChoiceNonExclusive}},
				{ID: "strict", Label: "Strict", Widget: core.InputWidgetCheckbox, Default: "true", Parser: core.ParseTruthyFalseyAsBool},
				{ID: "zips", Label: "Zips", Widget: core.InputWidgetFileSelection,
					FilePicker: &core.FilePickerOpts{Multiple: true, Extensions: []string{".zip"}}},
				{ID: "dir", Label: "Dir", Widget: core.InputWidgetDirSelection},
				{ID: "odd", Label: "Odd", Widget: "telepathy"},
			}},
		}

		tab.OpenForm(service, []core.KeyVal{{Key: "selected", Val: selected}})
		gf := tab.GUIForm
		assert.NotNil(t, gf)

		var args core.ServiceFnArgs
		var ferr *core.FormError
		gui.TkSync(func() {
			// defaults are shown
			assert.Equal(t, "bob", form_field(t, gf, "name").Input.Get())
			assert.Equal(t, "Classic", form_field(t, gf, "track").Input.Get())
			assert.Equal(t, "true", form_field(t, gf, "strict").Input.Get())

			form_field(t, gf, "track").Input.Set("Retail")
			form_field(t, gf, "tags").Input.Set("a\nc")
			form_field(t, gf, "strict").Input.Set("false")
			form_field(t, gf, "dir").Input.Set("/tmp")
			args, ferr = gf.SubmitFields()
		})

		assert.Nil(t, ferr)
		actual := map[string]any{}
		for _, kv := range args.ArgList {
			actual[kv.Key] = kv.Val
		}
		assert.Equal(t, selected, actual["selected"])
		assert.Equal(t, "bob", actual["name"])
		assert.Equal(t, "retail", actual["track"])
		assert.Equal(t, []any{"a", "c"}, actual["tags"])
		assert.Equal(t, false, actual["strict"])
		assert.Equal(t, "", actual["zips"]) // nothing chosen
		assert.Equal(t, "/tmp", actual["dir"])

		tab.CloseForm()
	})

	t.Run("status bar shows running jobs and WaitForIdle waits for them", func(t *testing.T) {
		assert.Equal(t, "idle", gui.StatusText())

		job := app.StartJob("checking for updates", 3)
		job.Tick(1)
		app.Flush()
		gui.TkSync(func() {})
		assert.Eventually(t, func() bool { return gui.StatusText() == "checking for updates (1/3)" }, time.Second, 5*time.Millisecond)

		go func() {
			time.Sleep(20 * time.Millisecond)
			job.Finish()
		}()
		gui.WaitForIdle()
		assert.Empty(t, app.Jobs())
		assert.Eventually(t, func() bool { return gui.StatusText() == "idle" }, time.Second, 5*time.Millisecond)
	})

	t.Run("busy rows are styled and return to normal", func(t *testing.T) {
		r := core.MakeResult(core.MakeNS("test", "test", "item"), "busy-item", "busy-item")
		app.AddReplaceResults(r).Wait()
		gui.WaitForIdle()

		background_and_foreground := func() (string, string) {
			var bg, fg string
			gui.TkSync(func() {
				fg = tab.RowOption("busy-item", "-foreground")
				bg = tab.RowOption("busy-item", "-background")
			})
			return bg, fg
		}

		app.UpdateResult("busy-item", func(r core.Result) core.Result {
			r.Tags.Add(core.TAG_BUSY)
			return r
		})
		gui.WaitForIdle()
		_, fg := background_and_foreground()
		assert.Equal(t, theme_light.colours[colour_row_busy], fg)

		app.UpdateResult("busy-item", func(r core.Result) core.Result {
			r.Tags.Remove(core.TAG_BUSY)
			r.Tags.Add(core.TAG_HAS_UPDATE)
			return r
		})
		gui.WaitForIdle()
		bg, fg := background_and_foreground()
		assert.Equal(t, "", fg)
		assert.Equal(t, theme_light.colours[colour_row_updated], bg)

		app.UpdateResult("busy-item", func(r core.Result) core.Result {
			r.Tags.Remove(core.TAG_HAS_UPDATE)
			return r
		})
		gui.WaitForIdle()
		bg, _ = background_and_foreground()
		assert.Equal(t, "", bg)
	})

	t.Run("a choice outside the choices fails validation", func(t *testing.T) {
		service := core.Service{
			ID: "choice", Fn: noop_fn,
			Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{
				{ID: "track", Widget: core.InputWidgetSelection,
					Choice: &core.ArgChoice{ChoiceList: []any{"retail"}, Exclusivity: core.ArgChoiceExclusive}},
			}},
		}
		called := atomic.Bool{}
		service.Fn = func(*core.App, core.ServiceFnArgs) core.ServiceResult {
			called.Store(true)
			return core.ServiceResult{}
		}
		tab.OpenForm(service, nil)
		var ferr *core.FormError
		gui.TkSync(func() {
			form_field(t, tab.GUIForm, "track").Input.Set("classic")
			_, ferr = tab.GUIForm.SubmitFields()
		})
		assert.NotNil(t, ferr)

		// pressing submit with the invalid value does not call the service
		submit_btn := tab.GUIForm.Fields[len(tab.GUIForm.Fields)-1].Input.(*TKButton)
		gui.TkSync(func() { submit_btn.Invoke() })
		gui.WaitForIdle()
		assert.False(t, called.Load())
		assert.NotNil(t, tab.GUIForm, "the form stays open")
		tab.CloseForm()
	})

	t.Run("an unknown widget is logged at ERROR naming the service and argument", func(t *testing.T) {
		var log_output bytes.Buffer
		prev := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&log_output, &slog.HandlerOptions{Level: slog.LevelError})))
		defer slog.SetDefault(prev)

		service := core.Service{
			ID: "odd-service", Fn: noop_fn,
			Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{
				{ID: "name", Widget: core.InputWidgetTextField},
				{ID: "odd-arg", Widget: "telepathy"},
			}},
		}
		tab.OpenForm(service, nil)
		assert.Len(t, tab.GUIForm.Fields, 3, "every argument still gets a field, plus submit")
		tab.CloseForm()

		actual := log_output.String()
		assert.Contains(t, actual, "level=ERROR")
		assert.Contains(t, actual, "odd-service")
		assert.Contains(t, actual, "odd-arg")
	})

	t.Run("removing a result removes its row and its children's rows from the index", func(t *testing.T) {
		ns := core.MakeNS("test", "test", "item")
		parent := core.MakeResult(ns, "parent-item", "parent-item")
		child := core.MakeResult(ns, "child-item", "child-item")
		child.ParentID = parent.ID
		app.AddReplaceResults(parent, child)
		gui.WaitForIdle()

		indexed := func(id string) bool {
			var present bool
			gui.TkSync(func() {
				fkey, in_item_index := tab.ItemFkeyIndex[id]
				_, in_fkey_index := tab.FkeyItemIndex[fkey]
				present = in_item_index || in_fkey_index
			})
			return present
		}
		assert.True(t, indexed(parent.ID))
		assert.True(t, indexed(child.ID))

		var tk_errors []error
		gui.TkSync(func() {
			interp := tk.MainInterp()
			prev := interp.FnErrorHandle
			interp.FnErrorHandle = func(err error) { tk_errors = append(tk_errors, err) }
			t.Cleanup(func() { gui.TkSync(func() { interp.FnErrorHandle = prev }) })
		})

		app.RemoveResult(parent.ID)
		gui.WaitForIdle()
		assert.False(t, indexed(parent.ID))
		assert.False(t, indexed(child.ID))
		assert.Empty(t, tk_errors)

		// a result added again with the same ID gets a new row
		app.AddReplaceResults(parent)
		gui.WaitForIdle()
		assert.True(t, indexed(parent.ID))
		var row_count int
		gui.TkSync(func() { row_count = tab.RowChildCount(parent.ID) })
		assert.Equal(t, 0, row_count)
	})

	t.Run("row expansion repaints", func(t *testing.T) {
		flicker_subtests(t, app, gui)
	})

	t.Run("lazy row expansion repaints", func(t *testing.T) {
		lazy_flicker_subtests(t, app, gui)
	})

	t.Run("search filter latency", func(t *testing.T) {
		search_latency_subtests(t, app, gui)
	})

	t.Run("column fitting", func(t *testing.T) {
		column_fitting_subtests(t, app, gui)
	})

	t.Run("text from results is shown and never evaluated", func(t *testing.T) {
		text_safety_subtests(t, app, gui)
	})

	t.Run("properties", func(t *testing.T) {
		check_properties(t, gui)
	})
	t.Run("the log", func(t *testing.T) {
		check_log(t, gui)
	})
	t.Run("cells", func(t *testing.T) {
		check_cells(t, gui)
	})
	t.Run("filters", func(t *testing.T) {
		check_filters(t, gui)
	})
	t.Run("what providers add to tabs", func(t *testing.T) {
		check_tab_parts(t, gui)
	})
	t.Run("the layout of a table", func(t *testing.T) {
		check_layout(t, gui)
	})
	t.Run("the status bar", func(t *testing.T) {
		check_status_bar(t, gui)
	})
	t.Run("themes", func(t *testing.T) {
		check_themes(t, gui)
	})
	t.Run("menus", func(t *testing.T) {
		check_menus(t, gui)
	})
	t.Run("columns sort by value", func(t *testing.T) {
		sorting_subtests(t, app, gui)
	})
}

// text that changes the meaning of a Tcl script when placed in it without escaping.
var script_payloads = []string{
	`x}} ; set ::pwned 1 ;#`,
	`[set ::pwned 1]`,
	`[exec true]`,
	"line one\nline two",
	`$::env(HOME)`,
	`{`,
	`"`,
	`\`,
	`-name`,
	`%W`,
	`a} ; b {c`,
	"emoji \U0001F600",
}

// fails when the Tcl variable `::pwned` exists, which a payload sets when it is evaluated.
func check_not_evaluated(t *testing.T, gui *GUIUI, label string) {
	t.Helper()
	var pwned bool
	gui.TkSync(func() {
		// unsafe: the script is a constant.
		pwned, _ = tk.MainInterp().UnsafeEvalAsBool("info exists ::pwned")
	})
	assert.False(t, pwned, "%s: a value was evaluated as script", label)
}

func text_safety_subtests(t *testing.T, app *core.App, gui *GUIUI) {
	ns := core.MakeNS(fitting_ns_major, "text-safety", "item")
	gui.AddTab("text-safety", func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab("text-safety")
	tab.SetColumnAttrs(fitting_columns())

	t.Run("rows show payloads in names and descriptions, when inserted and when redrawn", func(t *testing.T) {
		for i, p := range script_payloads {
			id := fmt.Sprintf("text-safety-%d", i)
			app.AddReplaceResults(core.MakeResult(ns, fitting_item{Name: p, Version: "1", Desc: p}, id)).Wait()
			gui.WaitForIdle()
			check_not_evaluated(t, gui, "insert "+p)
			gui.TkSync(func() {
				assert.Equal(t, p, tab.RowCell(id, core.ITEM_FIELD_NAME))
				assert.Equal(t, p, tab.RowCell(id, core.ITEM_FIELD_DESC))
			})

			app.UpdateResult(id, func(r core.Result) core.Result {
				r.Item = fitting_item{Name: p, Version: "2", Desc: p}
				return r
			})
			gui.WaitForIdle()
			check_not_evaluated(t, gui, "redraw "+p)
			gui.TkSync(func() {
				assert.Equal(t, "2", tab.RowCell(id, core.ITEM_FIELD_VERSION), "the row was redrawn")
				assert.Equal(t, p, tab.RowCell(id, core.ITEM_FIELD_NAME))
				assert.Equal(t, p, tab.RowCell(id, core.ITEM_FIELD_DESC))
			})
		}
	})

	t.Run("a description that is not valid UTF-8 is shown with a replacement character", func(t *testing.T) {
		id := "text-safety-latin-1"
		app.AddReplaceResults(core.MakeResult(ns, fitting_item{Name: "latin-1", Version: "1", Desc: "caf\xe9"}, id)).Wait()
		gui.WaitForIdle()
		gui.TkSync(func() {
			assert.Equal(t, "caf\uFFFD", tab.RowCell(id, core.ITEM_FIELD_DESC))
		})

		app.UpdateResult(id, func(r core.Result) core.Result {
			r.Item = fitting_item{Name: "latin-1", Version: "2", Desc: "caf\xe9 \xff"}
			return r
		})
		gui.WaitForIdle()
		gui.TkSync(func() {
			assert.Equal(t, "caf\uFFFD \uFFFD", tab.RowCell(id, core.ITEM_FIELD_DESC))
		})
	})

	t.Run("form labels and dialog messages show payloads verbatim", func(t *testing.T) {
		for _, p := range []string{`$::env(HOME)`, `[exec true]`, `x}} ; set ::pwned 1 ;#`} {
			service := core.Service{
				ID: "labels", Fn: noop_fn,
				Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{
					{ID: "name", Label: p, Description: p, Widget: core.InputWidgetTextField},
				}},
			}
			tab.OpenForm(service, nil)
			gui.TkSync(func() {
				field := form_field(t, tab.GUIForm, "name")
				assert.Equal(t, p, field.label.Text())
				assert.Equal(t, p, field.tooltip.Text())
			})
			tab.CloseForm()
			check_not_evaluated(t, gui, "form "+p)

			recorded := map[string]string{}
			gui.TkSync(func() {
				// unsafe: the scripts are constants. tk_messageBox is replaced so the dialog does not wait for a person.
				tk.MainInterp().UnsafeEval("rename tk_messageBox ::bw_saved_messagebox; proc tk_messageBox {args} {set ::bw_messagebox_args $args; return ok}")
				gui.ReportError(p, p+p)
				for _, option := range []string{"-title", "-message", "-detail"} {
					// unsafe: the script is built from constants.
					recorded[option], _ = tk.MainInterp().UnsafeEvalAsString("dict get [lrange $::bw_messagebox_args 0 end] " + option)
				}
				// unsafe: the script is a constant.
				tk.MainInterp().UnsafeEval("rename tk_messageBox {}; rename ::bw_saved_messagebox tk_messageBox")
			})
			assert.Equal(t, map[string]string{"-title": p, "-message": p, "-detail": p + p}, recorded)
			check_not_evaluated(t, gui, "dialog "+p)
		}
	})
}

func noop_fn(_ *core.App, _ core.ServiceFnArgs) core.ServiceResult { return core.ServiceResult{} }
