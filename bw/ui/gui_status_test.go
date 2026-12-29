package ui

import (
	"bw/core"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

// part of `Test_gui_live`, see there.
func check_status_bar(t *testing.T, gui *GUIUI) {
	app := gui.App()
	ns := core.MakeNS("test", "status", "item")
	clicked := 0
	app.RegisterService(core.ServiceGroup{NS: ns, ServiceList: []core.Service{{ID: "status-details", Label: "Details",
		Fn: func(app *core.App, _ core.ServiceFnArgs) core.ServiceResult {
			clicked++
			app.AddReplaceResults(core.MakeResult(core.MakeNS("test", "status", "details"), map[string]int{"things": 7}, "status:details")).Wait()
			app.DispatchAction(core.Action{Type: core.ACTION_OPEN_PROPERTIES, Payload: "status:details"})
			return core.ServiceResult{}
		}}}})
	count := func(app *core.App) core.StatusText {
		num := len(app.FilterResultListByNS(ns))
		if num == 0 {
			return core.StatusText{}
		}
		return core.StatusText{Text: fmt.Sprintf("%d things", num), ServiceID: "status-details"}
	}
	app.RegisterProvider(&parts_provider{id: "counter", status: count})
	click := func(label *tk.Label) {
		gui.TkSync(func() { tk.MainInterp().UnsafeEval(fmt.Sprintf("event generate %s <Button-1>", label.Id())) })
		gui.WaitForIdle()
	}
	item := func(id string) core.Result { return core.MakeResult(ns, named_item{id}, "status:"+id) }

	t.Run("it follows state while nothing runs", func(t *testing.T) {
		gui.WaitForIdle()
		assert.Equal(t, "idle", gui.StatusText())
		click(gui.mw.status_bar)
		assert.Equal(t, 0, clicked)
		app.AddReplaceResults(item("a"), item("b"), item("c")).Wait()
		gui.WaitForIdle()
		assert.Equal(t, "3 things", gui.StatusText())
		app.RemoveResult("status:c").Wait()
		gui.WaitForIdle()
		assert.Equal(t, "2 things", gui.StatusText())

		job := app.StartJob("counting", 0)
		assert.Eventually(t, func() bool { return gui.StatusText() == "counting" }, time.Second, 5*time.Millisecond)
		job.Finish()
		gui.WaitForIdle()
		assert.Equal(t, "2 things", gui.StatusText())
	})

	t.Run("clicking it can open Properties for what no tab lists", func(t *testing.T) {
		gui.SetActiveTab("parts")
		tab := gui.GetTab("parts")
		click(gui.mw.status_bar)
		assert.Equal(t, 1, clicked)
		gui.TkSync(func() { assert.Equal(t, -1, tab.RowChildCount("status:details"), "not in the tab") })
		assert.Equal(t, []string{"7"}, tab.PropertyValues())
		tab.CloseProperties()
	})

	t.Run("a newer version is a link", func(t *testing.T) {
		text := func() (out string) {
			gui.WaitForIdle()
			gui.TkSync(func() { out = gui.mw.newer_version.Text() })
			return out
		}
		opened := []string{}
		prev_open := app.OpenTarget
		app.OpenTarget = func(target string) error { opened = append(opened, target); return nil }
		defer func() { app.OpenTarget = prev_open }()
		assert.Equal(t, "", text())
		click(gui.mw.newer_version)
		assert.Empty(t, opened)

		job := app.StartJob("checking", 0)
		app.State().SetKeyAnyVal("app.update-url", "https://example.org/releases")
		app.State().SetKeyAnyVal("app.update-available", "8.1.0")
		job.Finish()
		assert.Equal(t, "version 8.1.0 is available", text())
		click(gui.mw.newer_version)
		assert.Equal(t, []string{"https://example.org/releases"}, opened)
		app.State().SetKeyAnyVal("app.update-available", "")
		app.State().SetKeyAnyVal("app.update-url", "")
	})
	app.RemoveResults(func(r core.Result) bool { return r.NS.Minor == "status" }).Wait()
	app.ProviderList = app.ProviderList[:len(app.ProviderList)-1]
}
