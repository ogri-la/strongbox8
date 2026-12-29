package ui

import (
	"bw/core"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

type props_part struct{ Version string }

// an item with nested values and links, that a service can change.
type props_item struct {
	Name     string
	Version  string
	Site     string
	Other    string
	PartList []props_part
	Pinned   bool
}

func (pi props_item) ItemKeys() []string { return []string{core.ITEM_FIELD_NAME} }
func (pi props_item) ItemMap() map[string]string {
	return map[string]string{core.ITEM_FIELD_NAME: pi.Name}
}
func (pi props_item) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}
func (pi props_item) ItemChildren(*core.App) []core.Result { return nil }

// part of `Test_gui_live`, see there.
func check_properties(t *testing.T, gui *GUIUI) {
	app := gui.App()
	ns := core.MakeNS("test", "properties", "item")
	gui.AddTab("props", func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab("props")
	tab.SetColumnAttrs([]UIColumn{{Title: core.ITEM_FIELD_NAME, Stretch: true, MinWidth: 10}})
	gui.SetActiveTab("props")
	gui.Show()

	// tests before this one may leave a window too small to show a row to click
	geometry := ""
	gui.TkSync(func() {
		// unsafe: the scripts are constants.
		geometry, _ = tk.MainInterp().UnsafeEvalAsString("wm geometry .")
		tk.MainInterp().UnsafeEval("wm geometry . 1200x800; update")
	})
	defer gui.TkSync(func() {
		// unsafe: the script holds a geometry Tk gave.
		tk.MainInterp().UnsafeEval("wm geometry . " + geometry + "; update")
	})

	opened := []string{}
	real_open := app.OpenTarget
	app.OpenTarget = func(target string) error { opened = append(opened, target); return nil }
	defer func() { app.OpenTarget = real_open }()

	// services for the item
	item_type := reflect.TypeFor[props_item]()
	set_pinned := func(pinned bool) func(*core.App, core.ServiceFnArgs) core.ServiceResult {
		return func(app *core.App, args core.ServiceFnArgs) core.ServiceResult {
			r := args.ArgList[0].Val.(*core.Result)
			app.UpdateResult(r.ID, func(r core.Result) core.Result {
				item := r.Item.(props_item)
				item.Pinned = pinned
				r.Item = item
				return r
			}).Wait()
			return core.ServiceResult{}
		}
	}
	is_pinned := func(want bool) func(*core.App, []core.Result) bool {
		return func(_ *core.App, selected []core.Result) bool { return selected[0].Item.(props_item).Pinned == want }
	}
	selection := core.ArgDef{ID: "selected", FromSelection: true}
	app.TypeMap[item_type] = []core.Service{
		{ID: "props-pin", Label: "Pin", Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{selection}}, Applicable: is_pinned(false), Fn: set_pinned(true)},
		{ID: "props-unpin", Label: "Unpin", Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{selection}}, Applicable: is_pinned(true), Fn: set_pinned(false)},
		{ID: "props-form", Label: "Rename", Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{selection, {ID: "name", Label: "Name", Default: "x"}}}, Fn: noop_fn},
	}
	defer delete(app.TypeMap, item_type)

	item := func(name string) props_item {
		return props_item{Name: name, Version: "1.2.3", Site: "https://example.org/" + name, Other: "http://example.org", PartList: []props_part{{"1.2.4"}, {"1.2.3"}}}
	}
	app.AddReplaceResults(core.MakeResult(ns, item("one"), "one"), core.MakeResult(ns, item("two"), "two"), core.MakeResult(ns, item("three"), "three")).Wait()
	gui.WaitForIdle()

	on_tk := func(fn func()) { gui.TkSync(fn) }
	// the rows shown, as "name=value", those below another indented
	rows := func() []string {
		gui.WaitForIdle()
		out := []string{}
		on_tk(func() {
			if tab.properties == nil {
				return
			}
			tree := tab.properties.tree
			for _, idx := range tree.GetFullKeys("0", "end") {
				// unsafe: the script holds a widget id and a row key.
				viewable, _ := tk.MainInterp().UnsafeEvalAsBool(tree.Tablelist.Id() + " isviewable " + idx)
				if !viewable {
					continue
				}
				name, _ := tree.CellCGet(idx+",0", "-text")
				value, _ := tree.CellCGet(idx+",1", "-text")
				depth := strings.Count(tab.properties.path_idx[idx], "\x1f") - 1
				out = append(out, strings.Repeat(" ", depth)+name+"="+value)
			}
		})
		return out
	}
	title := func() string {
		gui.WaitForIdle()
		text := ""
		on_tk(func() { text = tab.properties.title.Text() })
		return text
	}
	buttons := func() []string {
		gui.WaitForIdle()
		out := []string{}
		on_tk(func() {
			for _, button := range tab.properties.btn_list {
				out = append(out, button.Text())
			}
		})
		return out
	}
	press := func(label string) {
		on_tk(func() {
			for _, button := range tab.properties.btn_list {
				if button.Text() == label {
					button.Invoke()
					return
				}
			}
			t.Errorf("no button: %s", label)
		})
		gui.WaitForIdle()
	}
	choose := func(id_list ...string) {
		on_tk(func() {
			widj := tab.table_widj
			widj.SelectionClearRange("0", "end")
			for _, id := range id_list {
				widj.SelectionSet(tab.ItemFkeyIndex[id])
			}
			// unsafe: the script holds a widget id.
			tk.MainInterp().UnsafeEval("event generate " + widj.Tablelist.Id() + " <<TablelistSelect>>")
		})
		gui.WaitForIdle()
	}

	collapsed := []string{"Name=one", "Version=1.2.3", "Site=https://example.org/one", "Other=http://example.org", "PartList=2 items", "Pinned=false"}

	t.Run("an item is shown as it is", func(t *testing.T) {
		choose("one")
		on_tk(func() { tab.OpenProperties("one") })
		assert.Equal(t, collapsed, rows())
		assert.Equal(t, "one", title())
		on_tk(func() { assert.Equal(t, "ui.props_item", tab.properties.kind.Text()) })
		assert.Equal(t, []string{"Pin", "Rename", "Show log", "Copy as JSON"}, buttons())
		on_tk(func() {
			// unsafe: the script holds a widget id.
			width, _ := tk.MainInterp().UnsafeEvalAsInt("update; winfo width " + tab.details_widj.Id())
			assert.InDelta(t, props_width_px, width, 20)
		})
	})

	expanded := []string{"Name=one", "Version=1.2.3", "Site=https://example.org/one", "Other=http://example.org", "PartList=2 items", " 1=", " 2=", "Pinned=false"}

	t.Run("a change is shown and what was expanded stays so", func(t *testing.T) {
		on_tk(func() { tab.properties.tree.ExpandPartly1("4") })
		assert.Equal(t, expanded, rows())
		press("Pin")
		assert.Equal(t, append(expanded[:7:7], "Pinned=true"), rows())
		assert.Equal(t, []string{"Unpin", "Rename", "Show log", "Copy as JSON"}, buttons())
		press("Unpin")
	})

	t.Run("the panel follows the selection", func(t *testing.T) {
		choose("two")
		assert.Equal(t, "two", title())
		assert.Contains(t, rows(), "Site=https://example.org/two")
		choose("one", "two")
		assert.Equal(t, "Select one row", title())
		assert.Empty(t, rows())
		assert.Empty(t, buttons())
		choose("one")
		assert.Equal(t, "one", title())
	})

	t.Run("a selection elsewhere does not take the row's", func(t *testing.T) {
		on_tk(func() {
			tab.properties.tree.SelectionSet("0")
			assert.Len(t, tab.table_widj.CurSelection3(), 1)
			assert.Len(t, tab.properties.tree.CurSelection3(), 1)
		})
		assert.Equal(t, "one", title())
	})

	t.Run("only links are opened", func(t *testing.T) {
		on_tk(func() {
			links := []string{}
			for _, link := range tab.properties.links {
				links = append(links, link)
			}
			assert.Equal(t, []string{"https://example.org/one"}, links)
			tree := tab.properties.tree
			colour := func(row string) string {
				val, _ := tree.CellCGet(row+",1", "-foreground")
				return val
			}
			assert.Equal(t, theme_light.colours[colour_link], colour("2"))
			assert.NotEqual(t, theme_light.colours[colour_link], colour("3"))

			// click the value then the name of the link, then the value of the row below it
			for _, cell := range []string{"2,1", "2,0", "3,1"} {
				// unsafe: the script holds a widget id and a constant.
				_, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(`
					update
					set w %[1]s
					set body [$w bodypath]
					$w seecell %[2]s
					lassign [$w cellbbox %[2]s] x y width height
					set x [expr {$x + 5}]; set y [expr {$y + 5}]
					event generate $body <ButtonRelease-1> \
						-x [expr {$x - [winfo x $body]}] -y [expr {$y - [winfo y $body]}] \
						-rootx [expr {$x + [winfo rootx $w]}] -rooty [expr {$y + [winfo rooty $w]}]`, tree.Tablelist.Id(), cell))
				assert.NoError(t, err)
			}
		})
		assert.Equal(t, []string{"https://example.org/one"}, opened)
	})

	t.Run("the item can be copied", func(t *testing.T) {
		press("Copy as JSON")
		actual := props_item{}
		on_tk(func() { assert.NoError(t, json.Unmarshal([]byte(tk.GetClipboardText()), &actual)) })
		assert.Equal(t, item("one"), actual)
	})

	t.Run("properties return after a form", func(t *testing.T) {
		press("Rename")
		on_tk(func() {
			assert.NotNil(t, tab.GUIForm)
			assert.Nil(t, tab.properties)
			tab.close_details() // the close button
		})
		assert.Equal(t, "one", title())
		assert.Equal(t, expanded, rows())

		press("Rename")
		on_tk(func() {
			field := tab.GUIForm.Fields[len(tab.GUIForm.Fields)-1]
			field.Input.(*TKButton).Invoke()
		})
		assert.Equal(t, "one", title())
		on_tk(func() { assert.Nil(t, tab.GUIForm) })
	})

	t.Run("a row selected behind a form is shown after it", func(t *testing.T) {
		press("Rename")
		choose("two")
		on_tk(func() { tab.close_details() })
		assert.Equal(t, "two", title())
		choose("one")
	})

	t.Run("a change keeps the place in a long item", func(t *testing.T) {
		app.UpdateResult("one", func(r core.Result) core.Result {
			long := r.Item.(props_item)
			for i := range 200 {
				long.PartList = append(long.PartList, props_part{fmt.Sprint(i)})
			}
			r.Item = long
			return r
		}).Wait()
		gui.WaitForIdle()
		top := func() int {
			idx := 0
			on_tk(func() {
				// unsafe: the script holds a widget id.
				idx, _ = tk.MainInterp().UnsafeEvalAsInt("update; " + tab.properties.tree.Tablelist.Id() + " index top")
			})
			return idx
		}
		on_tk(func() {
			// unsafe: the script holds a widget id.
			tk.MainInterp().UnsafeEval(tab.properties.tree.Tablelist.Id() + " yview 100")
		})
		before := top()
		assert.Greater(t, before, 50)
		press("Pin")
		assert.Equal(t, before, top())
		choose("two")
		assert.Equal(t, 0, top(), "another item starts at its top")
		choose("one")
		press("Unpin")
	})

	t.Run("the menu offers it for one row", func(t *testing.T) {
		state := func(id_list ...string) map[string]string {
			out := map[string]string{}
			on_tk(func() {
				selected := []core.Result{}
				for _, id := range id_list {
					selected = append(selected, *app.GetResult(id))
				}
				menu := tab.context_menu(selected)
				// unsafe: the scripts hold a widget id and a number.
				last, _ := tk.MainInterp().UnsafeEvalAsInt(menu.Id() + " index end")
				for i := range last + 1 {
					label, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s entrycget %d -label", menu.Id(), i))
					if err == nil {
						out[label], _ = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s entrycget %d -state", menu.Id(), i))
					}
				}
			})
			return out
		}
		one := state("one")
		assert.Equal(t, "normal", one["Properties"])
		assert.Equal(t, "normal", one["Show log"])
		assert.Equal(t, "normal", one["Pin"])
		assert.Equal(t, "disabled", one["Unpin"])
		several := state("one", "two")
		assert.Equal(t, "disabled", several["Properties"])
		assert.Equal(t, "normal", several["Show log"])
	})

	t.Run("an item that is gone is not shown", func(t *testing.T) {
		app.RemoveResults(func(r core.Result) bool { return r.ID == "one" }).Wait()
		assert.Contains(t, []string{"This item is gone", "Select one row"}, title())
		assert.Empty(t, rows())
		assert.Empty(t, buttons())
	})

	t.Run("closing leaves nothing behind", func(t *testing.T) {
		on_tk(tab.close_details)
		choose("two")
		on_tk(func() {
			assert.Nil(t, tab.properties)
			assert.False(t, tab.properties_open)
			assert.Empty(t, tab.details_widj.Children())
		})
		tab.OpenForm(app.TypeMap[item_type][2], nil)
		tab.CloseForm()
		on_tk(func() { assert.Nil(t, tab.properties, "it was not open before the form") })
	})

	t.Run("values are never evaluated", func(t *testing.T) {
		payload := "x}} ; set ::pwned 1 ;# [set ::pwned 1] $::env(HOME)\nline"
		given := item(payload)
		given.PartList[0].Version = payload
		app.AddReplaceResults(core.MakeResult(ns, given, "payload")).Wait()
		on_tk(func() { tab.OpenProperties("payload") })
		assert.Contains(t, rows(), "Name="+payload)
		assert.Equal(t, payload, title())
		check_not_evaluated(t, gui, "properties")
		on_tk(tab.close_details)
	})
}

func Test_log_row__raw_data(t *testing.T) {
	assert.Equal(t, "log message", result_label(core.MakeResult(NS_LOG, log_row{}, "log:1")))
	given := log_row{about: "EveryAddon", item: core.LogItem{Level: slog.LevelWarn, Message: "failed", Meta: core.LogMeta{ItemID: "a", Details: "status=500"}}}
	value_list, err := core.RawData(given)
	assert.NoError(t, err)
	actual := map[string]string{}
	for _, value := range value_list {
		actual[value.Name] = value.Text
	}
	delete(actual, "Time")
	assert.Equal(t, map[string]string{"Level": "warn", "About": "EveryAddon", "ItemID": "a", "Message": "failed", "Details": "status=500"}, actual)
}

// draws an item with as many releases as a long-lived addon has:
//
//	go test -run ^$ -bench properties ./ui
func Benchmark_properties(b *testing.B) {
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
	type release struct{ Version, DownloadURL, Published, AssetName string }
	item := struct{ ReleaseList []release }{}
	for i := range 105 {
		item.ReleaseList = append(item.ReleaseList, release{fmt.Sprint(i), "https://example.org/x.zip", "2026-01-01", "x.zip"})
	}
	ns := core.MakeNS("bench", "properties", "item")
	gui.AddTab("bench", func(r core.Result) bool { return r.NS == ns })
	app.AddReplaceResults(core.MakeResult(ns, item, "a")).Wait()
	tab := gui.GetTab("bench")
	gui.TkSync(func() { tab.OpenProperties("a") })
	for b.Loop() {
		gui.TkSync(tab.draw_properties)
	}
}
