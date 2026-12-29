package ui

import (
	"bw/core"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

// a provider that adds to tabs. `start_err` is why it fails to start, if it does.
type parts_provider struct {
	id           string
	start_err    error
	service_list []core.Service
	parts        []core.TabParts
	status       func(*core.App) core.StatusText
}

func (pp *parts_provider) ID() string        { return pp.id }
func (pp *parts_provider) Menu() []core.Menu { return nil }
func (pp *parts_provider) Status(app *core.App) core.StatusText {
	if pp.status == nil {
		return core.StatusText{}
	}
	return pp.status(app)
}
func (pp *parts_provider) Tabs() []core.TabParts {
	return pp.parts
}
func (pp *parts_provider) ServiceList() []core.ServiceGroup {
	start := core.StartProviderService(func(*core.App, core.ServiceFnArgs) core.ServiceResult {
		return core.ServiceResult{Err: pp.start_err}
	})
	return []core.ServiceGroup{{NS: core.MakeNS(pp.id, "", ""), ServiceList: append([]core.Service{start}, pp.service_list...)}}
}

// part of `Test_gui_live`, see there.
func check_tab_parts(t *testing.T, gui *GUIUI) {
	app := gui.App()
	const name_col = core.ITEM_FIELD_NAME
	ns := core.MakeNS("test", "parts", "item")
	gui.AddTab("parts", func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab("parts")
	tab.SetColumnAttrs([]UIColumn{{Title: name_col}})
	tab.SetSearchFilter(func(text string, row map[string]string) bool { return strings.Contains(row[name_col], text) })

	ran := 0
	polish := core.Service{ID: "polish", Label: "Polish all",
		Fn:         func(*core.App, core.ServiceFnArgs) core.ServiceResult { ran++; return core.ServiceResult{} },
		Applicable: func(app *core.App, _ []core.Result) bool { return app.GetResult("dull") != nil },
	}
	height := func() (out int) {
		gui.TkSync(func() {
			out, _ = tk.MainInterp().UnsafeEvalAsInt("update; winfo height " + tab.search_bar.Id())
		})
		return out
	}
	gui.Show()
	gui.SetActiveTab("parts")
	bare_height := height()

	prev := slog.Default()
	defer slog.SetDefault(prev)
	slog.SetDefault(slog.New(app.LogHandler(slog.DiscardHandler)))

	broken := &parts_provider{id: "broken", start_err: errors.New("no"), service_list: []core.Service{{ID: "break", Label: "Break", Fn: noop_fn}},
		parts: []core.TabParts{{Tab: "parts", ServiceIDs: []string{"break"}}}}
	working := &parts_provider{id: "working", service_list: []core.Service{polish},
		parts: []core.TabParts{{Tab: "parts", ServiceIDs: []string{"nothing", "polish"}, EmptyMessage: "Nothing here"}, {Tab: "no such tab", EmptyMessage: "x"}}}
	app.RegisterProvider(broken)
	app.RegisterProvider(working)
	app.StartProviders()
	gui.AddTabParts()

	button := func() (label string, enabled bool) {
		gui.WaitForIdle()
		gui.TkSync(func() {
			if assert.Len(t, tab.button_list, 1) {
				btn := tab.button_list[0].button
				state, _ := tk.MainInterp().UnsafeEvalAsString(btn.Id() + " cget -state")
				label, enabled = btn.Text(), state == "normal"
			}
		})
		return label, enabled
	}
	message_shown := func() (shown bool) {
		gui.WaitForIdle()
		gui.TkSync(func() {
			// what is on top where it is
			shown, _ = tk.MainInterp().UnsafeEvalAsBool(fmt.Sprintf(
				"update; set w %s; expr {[winfo ismapped $w] && [winfo containing [expr {[winfo rootx $w] + 5}] [expr {[winfo rooty $w] + 5}]] eq $w}", tab.empty_message.Id()))
		})
		return shown
	}
	item := func(id string) core.Result { return core.MakeResult(ns, named_item{"name of " + id}, id) }

	t.Run("those that cannot be shown are named", func(t *testing.T) {
		details := []string{}
		for _, entry := range app.Log() {
			if entry.Level == slog.LevelWarn {
				details = append(details, entry.Meta.Details)
			}
		}
		assert.Contains(t, strings.Join(details, "\n"), "nothing")
		assert.Contains(t, strings.Join(details, "\n"), "no such tab")
	})

	t.Run("a button follows its service", func(t *testing.T) {
		label, enabled := button()
		assert.Equal(t, "Polish all", label)
		assert.False(t, enabled)
		assert.True(t, message_shown())

		app.AddReplaceResults(item("dull"), item("shiny")).Wait()
		_, enabled = button()
		assert.True(t, enabled)
		assert.False(t, message_shown())
		gui.TkSync(func() { tab.button_list[0].button.Invoke() })
		gui.WaitForIdle()
		assert.Equal(t, 1, ran)
		assert.InDelta(t, bare_height, height(), 12, "the bar is as tall as a button, not half the window")
	})

	t.Run("adding them again changes nothing", func(t *testing.T) {
		gui.AddTabParts()
		_, enabled := button()
		assert.True(t, enabled)
	})

	t.Run("a tab is searched", func(t *testing.T) {
		gui.SetActiveTab("everything")
		app.DispatchAction(core.Action{Type: core.ACTION_SEARCH_TAB, Payload: core.TabSearch{Tab: "parts", Text: "shiny"}})
		gui.WaitForIdle()
		assert.Equal(t, tab, gui.GetCurrentTab())
		gui.TkSync(func() {
			assert.Equal(t, "shiny", tab.search_entry.Text())
			assert.Equal(t, "1", tab.RowOption("dull", "-hide"))
			assert.Equal(t, "0", tab.RowOption("shiny", "-hide"))
			tab.ApplySearchFilter("nothing matches")
		})
		assert.False(t, message_shown(), "a table whose rows are all hidden is not empty")
		gui.TkSync(func() { tab.ApplySearchFilter("") })
	})

	t.Run("the item in use is bold", func(t *testing.T) {
		tagged := func(tag bool) func(core.Result) core.Result {
			return func(r core.Result) core.Result {
				if tag {
					r.Tags.Add(core.TAG_CURRENT)
				} else {
					r.Tags.Remove(core.TAG_CURRENT)
				}
				return r
			}
		}
		fonts := func() (out []string) {
			gui.WaitForIdle()
			gui.TkSync(func() { out = []string{tab.RowOption("dull", "-font"), tab.RowOption("shiny", "-font")} })
			return out
		}
		app.UpdateResult("dull", tagged(true)).Wait()
		assert.Equal(t, []string{GUI_FONT_BOLD, ""}, fonts())
		app.UpdateResult("dull", tagged(false)).Wait()
		app.UpdateResult("shiny", tagged(true)).Wait()
		assert.Equal(t, []string{"", GUI_FONT_BOLD}, fonts())
	})

	t.Run("the message returns with the last row gone", func(t *testing.T) {
		app.RemoveResult("dull").Wait()
		app.RemoveResult("shiny").Wait()
		assert.True(t, message_shown())
	})
}
