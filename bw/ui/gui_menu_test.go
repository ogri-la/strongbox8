package ui

import (
	"bw/core"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

func Test_tk_key(t *testing.T) {
	cases := map[string]string{
		"F5": "<F5>", "F12": "<F12>", "Ctrl+Q": "<Control-q>", "Ctrl+Shift+S": "<Control-Shift-S>", "Alt+1": "<Alt-Key-1>",
	}
	for given, expected := range cases {
		actual, err := tk_key(given)
		assert.NoError(t, err, given)
		assert.Equal(t, expected, actual, given)
	}
	for _, given := range []string{"", "Q", "Ctrl+", "Ctrl", "F0", "F13", "Hyper+Q", "Ctrl+Quit", "Ctrl+[exit]"} {
		_, err := tk_key(given)
		assert.Error(t, err, given)
	}
}

func Test_menu_underlines(t *testing.T) {
	cases := []struct {
		given    []string
		expected []int
	}{
		{[]string{"File", "Edit", "View"}, []int{0, 0, 0}},
		{[]string{"Catalogue", "Cache", "Preferences", "Provider Services"}, []int{0, 1, 0, 1}},
		{[]string{"A", "a"}, []int{0, -1}},
		{[]string{"", "3 D"}, []int{-1, 2}},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, menu_underlines(c.given), c.given)
	}
}

// part of `Test_gui_live`, see there.
func check_menus(t *testing.T, gui *GUIUI) {
	app := gui.App()
	ns := core.MakeNS("test", "menus", "service")
	prev := slog.Default()
	defer slog.SetDefault(prev)
	slog.SetDefault(slog.New(app.LogHandler(slog.DiscardHandler)))

	dark, usable, ran := true, true, []string{} // the first two are read and set on the Tk thread
	named := func(id string, applicable *bool) core.Service {
		return core.Service{ID: id, Label: id,
			Interface:  core.ServiceInterface{ArgDefList: []core.ArgDef{{ID: "name", Label: "Name", Widget: core.InputWidgetTextField}}},
			Applicable: func(*core.App, []core.Result) bool { return *applicable },
			Fn: func(_ *core.App, args core.ServiceFnArgs) core.ServiceResult {
				ran = append(ran, fmt.Sprint(id, ":", args.ArgList[0].Val))
				return core.ServiceResult{}
			}}
	}
	yes := true
	app.RegisterService(core.ServiceGroup{NS: ns, ServiceList: []core.Service{named("choose", &yes), named("careful", &usable)}})
	given := func(name string) []core.KeyVal { return []core.KeyVal{{Key: "name", Val: name}} }
	prev_menu := app.Menu
	defer func() { app.Menu = prev_menu; gui.RebuildMenu() }()
	app.Menu = []core.Menu{{Name: "Testing", MenuItemList: []core.MenuItem{
		{Name: "Dark", Ticked: func(*core.App) bool { return dark }, Fn: func(*core.App) { dark = !dark }},
		core.MENU_SEP,
		{Name: "Short", ServiceID: "choose", ArgList: given("short")},
		{Name: "Full", ServiceID: "choose", ArgList: given("full"), Key: "F6"},
		{Name: "Careful", ServiceID: "careful", ArgList: given("x"), Key: "F7"},
		{Name: "Again", ServiceID: "choose", ArgList: given("again"), Key: "F6"},
		{Name: "Odd", ServiceID: "choose", ArgList: given("odd"), Key: "Hyper+Q"},
		{Name: "Asks", ServiceID: "choose"},
	}}}
	gui.RebuildMenu()

	// opens the menu named `name` and returns its entries
	open := func(name string) (out []string) {
		gui.WaitForIdle()
		gui.TkSync(func() {
			menu := gui.menus[name].menu
			tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("eval [%s cget -postcommand]", menu.Id()))
			out = menu_entries(menu)
		})
		return out
	}
	choose := func(name string, label string) {
		open(name)
		gui.TkSync(func() {
			_, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s invoke {%s}", gui.menus[name].menu.Id(), label))
			assert.NoError(t, err)
		})
		gui.WaitForIdle()
	}

	t.Run("ticks and disabled items are worked out as a menu opens", func(t *testing.T) {
		assert.Equal(t, []string{"[x] Dark", "--", "Short", "Full", "Careful", "Again", "Odd", "Asks"}, open("Testing"))
		choose("Testing", "Dark")
		gui.TkSync(func() { usable = false })
		assert.Equal(t, []string{"[ ] Dark", "--", "Short", "Full", "(Careful)", "Again", "Odd", "Asks"}, open("Testing"))
		gui.TkSync(func() { usable = true })
	})

	t.Run("an item gives its service arguments, and a form asks for others", func(t *testing.T) {
		ran = nil
		choose("Testing", "Full")
		choose("Testing", "Short")
		assert.Equal(t, []string{"choose:full", "choose:short"}, ran)
		assert.Nil(t, gui.GetCurrentTab().GUIForm)
		choose("Testing", "Asks")
		tab := gui.GetCurrentTab()
		assert.Eventually(t, func() bool { open := false; gui.TkSync(func() { open = tab.GUIForm != nil }); return open }, time.Second, 5*time.Millisecond)
		tab.CloseForm()
		assert.Len(t, ran, 2)
	})

	t.Run("a menu with nothing in it is disabled", func(t *testing.T) {
		state := func(name string) (out string) {
			gui.TkSync(func() {
				out, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s entrycget {%s} -state", gui.menu_bar.Id(), name))
			})
			return out
		}
		assert.Equal(t, "normal", state("Testing"))
		if !THEME_EDITOR_BUILT_IN {
			assert.Equal(t, "disabled", state("Edit"))
		}
	})

	t.Run("an item of Provider Services opens its form", func(t *testing.T) {
		done := make(chan struct{})
		go func() { choose("Provider Services", "choose"); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the GUI has stopped")
		}
		tab := gui.GetCurrentTab()
		assert.Eventually(t, func() bool { open := false; gui.TkSync(func() { open = tab.GUIForm != nil }); return open }, time.Second, 5*time.Millisecond)
		tab.CloseForm()
	})

	pointer := os_has_pointer(gui)
	gui.SetActiveTab("parts")
	press := func(key string) {
		gui.TkSync(func() { tk.MainInterp().UnsafeEval("focus -force [focus -lastfor .]; update") })
		use_pointer(t, "key", key)
		gui.WaitForIdle()
	}

	t.Run("keys", func(t *testing.T) {
		if !pointer {
			t.Skip("no display to press keys on")
		}
		tab := gui.GetTab("parts")
		ran = nil
		gui.TkSync(func() { tk.MainInterp().UnsafeEval("focus -force " + tab.table_widj.Tablelist.Id()) })
		press("F6")
		assert.Equal(t, []string{"choose:full"}, ran, "from a table, once, for the first with that key")

		gui.TkSync(func() {
			tab.search_entry.SetText("bagnon")
			tk.MainInterp().UnsafeEval("focus -force " + tab.search_entry.Id())
		})
		press("F6")
		assert.Len(t, ran, 2, "from a text box")
		gui.TkSync(func() { assert.Equal(t, "bagnon", tab.search_entry.Text()); tab.clear_search() })

		gui.TkSync(func() { usable = false })
		press("F7")
		assert.Len(t, ran, 2, "disabled")
		gui.TkSync(func() { usable = true })
		press("F7")
		assert.Equal(t, "careful:x", ran[2])

		gui.RebuildMenu()
		press("F6")
		assert.Len(t, ran, 4, "bound once however often the menus are built")

		details := []string{}
		for _, item := range app.Log() {
			if item.Level == slog.LevelWarn {
				details = append(details, item.Meta.Details)
			}
		}
		assert.Contains(t, strings.Join(details, "\n"), "Again")
		assert.Contains(t, strings.Join(details, "\n"), "Hyper+Q")
		assert.Equal(t, "F6", accelerator(gui, "Testing", "Full"))
		assert.Equal(t, "", accelerator(gui, "Testing", "Again"))
		assert.Equal(t, "Ctrl+Q", accelerator(gui, "File", "Quit"))
	})

	t.Run("Alt opens a menu", func(t *testing.T) {
		if !pointer {
			t.Skip("no display to press keys on")
		}
		underline := ""
		gui.TkSync(func() {
			underline, _ = tk.MainInterp().UnsafeEvalAsString(gui.menu_bar.Id() + " entrycget Testing -underline")
		})
		assert.Equal(t, "0", underline, "T is not used by another")
		gui.TkSync(func() { dark = true })
		use_pointer(t, "key", "alt+t")
		time.Sleep(100 * time.Millisecond)
		use_pointer(t, "key", "Return") // the first item, "Dark"
		gui.WaitForIdle()
		gui.TkSync(func() { assert.False(t, dark, "opened, and its first item chosen") })
	})

	t.Run("Esc closes the side panel", func(t *testing.T) {
		if !pointer {
			t.Skip("no display to press keys on")
		}
		tab := gui.GetTab("parts")
		panel := func() (out string) {
			gui.TkSync(func() {
				switch {
				case tab.GUIForm != nil:
					out = "form"
				case tab.properties != nil:
					out = "properties"
				}
			})
			return out
		}
		app.AddReplaceResults(core.MakeResult(core.MakeNS("test", "parts", "item"), named_item{"x"}, "esc-item")).Wait()
		gui.TkSync(func() { tab.OpenProperties("esc-item") })
		service, _ := app.FindService("choose")
		tab.OpenForm(service, nil)
		assert.Equal(t, "form", panel())
		press("Escape")
		assert.Equal(t, "properties", panel())
		press("Escape")
		assert.Equal(t, "", panel())
		press("Escape")
		app.RemoveResult("esc-item").Wait()
	})

	t.Run("View lists the tabs", func(t *testing.T) {
		assert.Contains(t, open("View"), "[x] parts")
		assert.Contains(t, open("View"), "[ ] everything")
		choose("View", "everything")
		assert.Equal(t, "everything", gui.GetCurrentTab().title)
		assert.Contains(t, open("View"), "[ ] parts")
		assert.Contains(t, open("View"), "[x] everything")
	})

	t.Run("About has links", func(t *testing.T) {
		opened := []string{}
		prev_open := app.OpenTarget
		app.OpenTarget = func(target string) error { opened = append(opened, target); return nil }
		defer func() { app.OpenTarget = prev_open }()
		app.State().SetKeyAnyVal("app.name", "testbox")
		app.State().SetKeyAnyVal("app.about", `version: 1.2.3\nhttps://example.org/testbox`)
		choose("Help", "About")
		choose("Help", "About") // there is only ever one
		gui.TkSync(func() {
			if assert.NotNil(t, gui.about) {
				texts := []string{}
				for _, label := range gui.about.lines {
					texts = append(texts, label.Text())
				}
				assert.Equal(t, []string{"testbox", "version: 1.2.3", "https://example.org/testbox"}, texts)
				for _, label := range gui.about.lines {
					tk.MainInterp().UnsafeEval(fmt.Sprintf("event generate %s <Button-1>", label.Id()))
				}
			}
		})
		assert.Equal(t, []string{"https://example.org/testbox"}, opened)
		gui.TkSync(func() {
			tk.MainInterp().UnsafeEval(fmt.Sprintf("focus -force %[1]s; update; event generate %[1]s <Escape>", gui.about.window.Id()))
			assert.Nil(t, gui.about)
		})
	})
}

// returns the key shown beside the item labelled `label` in the menu named `name`.
func accelerator(gui *GUIUI, name string, label string) (out string) {
	gui.TkSync(func() {
		out, _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s entrycget {%s} -accelerator", gui.menus[name].menu.Id(), label))
	})
	return out
}
