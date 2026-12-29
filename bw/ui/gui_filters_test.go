package ui

import (
	"bw/core"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/quick"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

func Test_filter_matches(t *testing.T) {
	only := core.TabFilter{Column: "starred", Only: "★"}
	one := core.TabFilter{Column: "host"}
	many := core.TabFilter{Column: "tags", Separator: ", "}
	cases := []struct {
		label    string
		filter   core.TabFilter
		chosen   []string
		all      bool
		cell     string
		expected bool
	}{
		{"nothing chosen", one, nil, false, "github", true},
		{"nothing chosen, blank", many, nil, true, "", true},
		{"only, ticked", only, []string{"★"}, false, "★", true},
		{"only, ticked, another value", only, []string{"★"}, false, "☆", false},
		{"one of the values", one, []string{"gitlab", "github"}, false, "github", true},
		{"none of the values", one, []string{"gitlab"}, false, "github", false},
		{"part of a value", one, []string{"git"}, false, "github", false},
		{"blank", one, []string{"github"}, false, "", false},
		{"any", many, []string{"bags", "bank"}, false, "map, bags", true},
		{"all, one missing", many, []string{"bags", "bank"}, true, "map, bags", false},
		{"all", many, []string{"bags", "bank"}, true, "bank, map, bags", true},
		{"any, blank", many, []string{"bags"}, false, "", false},
		{"any, part of a value", many, []string{"bag"}, false, "bags", false},
	}
	for _, c := range cases {
		given := filter_state{TabFilter: c.filter, chosen: c.chosen, all: c.all}
		assert.Equal(t, c.expected, given.matches(map[string]string{c.filter.Column: c.cell}), c.label)
	}
}

// choosing another value never hides a row when any will do, and never shows one when all must match.
func Test_filter_matches__property(t *testing.T) {
	names := func(bits uint8) []string {
		out := []string{}
		for i := range 8 {
			if bits&(1<<i) != 0 {
				out = append(out, fmt.Sprint("t", i))
			}
		}
		return out
	}
	property := func(cell, chosen uint8, extra uint8) bool {
		row := map[string]string{"tags": strings.Join(names(cell), ", ")}
		given := filter_state{TabFilter: core.TabFilter{Column: "tags", Separator: ", "}, chosen: names(chosen)}
		if len(given.chosen) == 0 {
			return given.matches(row)
		}
		more := given
		more.chosen = append(slices.Clone(given.chosen), fmt.Sprint("t", extra%8))
		any_kept := !given.matches(row) || more.matches(row)
		given.all, more.all = true, true
		all_kept := given.matches(row) || !more.matches(row)
		return any_kept && all_kept
	}
	assert.NoError(t, quick.Check(property, nil))
}

func Test_column_values(t *testing.T) {
	cells := map[string]map[string]string{"k1": {"c": "b, a"}, "k2": {"c": "a"}, "k3": {"c": ""}, "k4": {}}
	assert.Equal(t, []string{"a", "b"}, column_values(cells, core.TabFilter{Column: "c", Separator: ", "}))
	assert.Equal(t, []string{"a", "b, a"}, column_values(cells, core.TabFilter{Column: "c"}))
}

// an addon as a search tab shows it.
type shop_item struct {
	Name, Host, Tags string
	Starred          bool
}

func (si shop_item) ItemKeys() []string {
	return []string{core.ITEM_FIELD_NAME, "host", "tags", "starred"}
}
func (si shop_item) ItemMap() map[string]string {
	return map[string]string{core.ITEM_FIELD_NAME: si.Name, "host": si.Host, "tags": si.Tags, "starred": map[bool]string{true: "★", false: "☆"}[si.Starred]}
}
func (si shop_item) ItemHasChildren() core.ITEM_CHILDREN_LOAD { return core.ITEM_CHILDREN_LOAD_FALSE }
func (si shop_item) ItemChildren(*core.App) []core.Result     { return nil }

// part of `Test_gui_live`, see there.
func check_filters(t *testing.T, gui *GUIUI) {
	app := gui.App()
	const name_col = core.ITEM_FIELD_NAME
	ns := core.MakeNS("test", "shop", "item")
	owned_ns := core.MakeNS("test", "shop", "owned")
	gui.AddTab("shop", func(r core.Result) bool { return r.NS == ns })
	gui.AddTab("owned", func(r core.Result) bool { return r.NS == owned_ns })
	tab, owned := gui.GetTab("shop"), gui.GetTab("owned")
	tab.SetColumnAttrs([]UIColumn{{Title: name_col}, {Title: "host"}, {Title: "tags", FilterTab: "shop"}, {Title: "starred"}})
	owned.SetColumnAttrs([]UIColumn{{Title: name_col}, {Title: "tags", FilterTab: "shop"}})
	tab.SetSearchFilter(func(text string, row map[string]string) bool { return strings.Contains(row[name_col], text) })

	app.TabPartsList = append(app.TabPartsList, core.TabParts{Tab: "shop", NoMatchMessage: "Nothing found", EmptyMessage: "Nothing here", FilterList: []core.TabFilter{
		{Column: "starred", Label: "starred only", Only: "★"},
		{Column: "host", Label: "host"},
		{Column: "tags", Label: "tags", Separator: ", "},
		{Column: "no such column", Label: "x"},
	}})
	gui.AddTabParts()

	item := func(id string, host string, tags string, starred bool) core.Result {
		return core.MakeResult(ns, shop_item{id, host, tags, starred}, "shop:"+id)
	}
	app.AddReplaceResults(item("bagnon", "wowi", "bags, bank", true), item("bagsy", "github", "", true), item("mapster", "wowi", "map, bags", false)).Wait()
	app.AddReplaceResults(core.MakeResult(owned_ns, shop_item{Name: "mine", Tags: "map, quests"}, "owned:mine")).Wait()
	pointer := os_has_pointer(gui)
	gui.SetActiveTab("shop")

	shown := func() []string {
		gui.WaitForIdle()
		out := []string{}
		gui.TkSync(func() {
			for id, fkey := range tab.ItemFkeyIndex {
				if !tab.hidden_rows.Contains(fkey) {
					out = append(out, strings.TrimPrefix(id, "shop:"))
				}
			}
		})
		slices.Sort(out)
		return out
	}
	filter := func(column string) (out *tab_filter) {
		gui.TkSync(func() { out = tab.find_filter(column) })
		return out
	}
	choose := func(column string, value_list ...string) {
		gui.TkSync(func() { tab.set_filter(column, value_list) })
	}
	clear_enabled := func() (out bool) {
		gui.TkSync(func() { out = tab.clear_button.State() == tk.StateNormal })
		return out
	}
	all_rows := []string{"bagnon", "bagsy", "mapster"}

	t.Run("filters are for columns that exist", func(t *testing.T) {
		assert.NotNil(t, filter("host"))
		assert.Nil(t, filter("no such column"))
		assert.Equal(t, all_rows, shown())
		assert.False(t, clear_enabled())
	})

	t.Run("each control filters, together with the others and the text", func(t *testing.T) {
		gui.TkSync(func() { tab.find_filter("starred").tick.Invoke() })
		assert.Equal(t, []string{"bagnon", "bagsy"}, shown())
		assert.True(t, clear_enabled())

		gui.TkSync(func() {
			menu := tk.NewMenu(tab.search_bar)
			menu.SetTearoff(false)
			tab.fill_filter_menu(menu, tab.find_filter("host"))
			assert.Equal(t, []string{"[ ] github", "[ ] wowi"}, menu_entries(menu))
			_, err := tk.MainInterp().UnsafeEvalAsString(menu.Id() + " invoke github")
			assert.NoError(t, err)
		})
		assert.Equal(t, []string{"bagsy"}, shown())
		gui.TkSync(func() { assert.Equal(t, "host: github", tab.find_filter("host").menu_button.Text()) })

		gui.TkSync(func() { tab.find_filter("starred").tick.Invoke() })
		choose("host", "wowi")
		gui.TkSync(func() { tab.search_entry.SetText("map"); tab.ApplySearchFilter("map") })
		assert.Equal(t, []string{"mapster"}, shown())

		gui.TkSync(func() { tab.clear_button.Invoke() })
		assert.Equal(t, all_rows, shown())
		assert.False(t, clear_enabled())
		gui.TkSync(func() {
			assert.Equal(t, "", tab.search_entry.Text())
			assert.Equal(t, "host: any", tab.find_filter("host").menu_button.Text())
			assert.False(t, tab.find_filter("starred").tick.IsChecked())
		})
	})

	t.Run("the menu follows the rows, and keeps what is chosen", func(t *testing.T) {
		entries := func() (out []string) {
			gui.WaitForIdle()
			gui.TkSync(func() {
				menu := tk.NewMenu(tab.search_bar)
				menu.SetTearoff(false)
				tab.fill_filter_menu(menu, tab.find_filter("host"))
				out = menu_entries(menu)
			})
			return out
		}
		app.AddReplaceResults(item("other", "gitlab", "", false)).Wait()
		assert.Equal(t, []string{"[ ] github", "[ ] gitlab", "[ ] wowi"}, entries())
		choose("host", "gitlab")
		app.RemoveResult("shop:other").Wait()
		assert.Equal(t, []string{"[ ] github", "[x] gitlab", "[ ] wowi"}, entries())
		choose("host")
		assert.Equal(t, []string{"[ ] github", "[ ] wowi"}, entries())
	})

	t.Run("values are chosen from a cell and removed beside the search box", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		var offered []string
		pick := ""
		gui.PopupMenu = func(menu *tk.Menu, _ int, _ int) { // called on the Tk thread
			offered = menu_entries(menu)
			if pick != "" {
				tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("%s invoke {%s}", menu.Id(), pick))
			}
		}
		defer func() { gui.PopupMenu = popup_menu }()

		pick = "bags"
		point_at_cell(t, gui, tab, "shop:bagnon", "tags")
		use_pointer(t, "click", "1")
		assert.Equal(t, []string{"bagnon", "mapster"}, shown())
		assert.Equal(t, []string{"bags", "bank"}, offered)
		time.Sleep(400 * time.Millisecond) // not a double click
		pick = "bank"
		point_at_cell(t, gui, tab, "shop:bagnon", "tags")
		use_pointer(t, "click", "1")
		assert.Equal(t, []string{"bagnon", "mapster"}, shown(), "any of them")
		gui.TkSync(func() { tab.set_filter_all("tags", true) })
		assert.Equal(t, []string{"bagnon"}, shown(), "all of them")

		value_buttons := func() (out []string) {
			gui.TkSync(func() {
				for _, button := range tab.find_filter("tags").value_buttons {
					out = append(out, button.Text())
				}
			})
			return out
		}
		assert.Equal(t, []string{"bags ✕", "bank ✕"}, value_buttons())
		gui.TkSync(func() { tab.find_filter("tags").value_buttons[1].Invoke() })
		assert.Equal(t, []string{"bags ✕"}, value_buttons())
		assert.Equal(t, []string{"bagnon", "mapster"}, shown())
		gui.TkSync(func() { tab.find_filter("tags").value_buttons[0].Invoke() })
		assert.Empty(t, value_buttons())
		assert.Equal(t, all_rows, shown())

		offered = nil
		point_at_cell(t, gui, tab, "shop:bagsy", "tags") // blank
		use_pointer(t, "click", "1")
		assert.Empty(t, offered)
	})

	t.Run("a cell of another tab filters by its value alone", func(t *testing.T) {
		if !pointer {
			t.Skip("no pointer")
		}
		gui.PopupMenu = func(menu *tk.Menu, _ int, _ int) { tk.MainInterp().UnsafeEvalAsString(menu.Id() + " invoke map") }
		defer func() { gui.PopupMenu = popup_menu }()
		choose("starred", "★")
		gui.TkSync(func() { tab.search_entry.SetText("bag"); tab.ApplySearchFilter("bag") })
		gui.SetActiveTab("owned")
		point_at_cell(t, gui, owned, "owned:mine", "tags")
		use_pointer(t, "click", "1")
		assert.Equal(t, []string{"mapster"}, shown())
		assert.Equal(t, tab, gui.GetCurrentTab())
		gui.TkSync(func() { assert.Equal(t, "", tab.search_entry.Text()) })
		gui.TkSync(tab.clear_search)
	})

	t.Run("a provider's search replaces the filters", func(t *testing.T) {
		choose("host", "github")
		app.DispatchAction(core.Action{Type: core.ACTION_SEARCH_TAB, Payload: core.TabSearch{Tab: "shop", Text: "map"}})
		assert.Equal(t, []string{"mapster"}, shown())
		gui.TkSync(tab.clear_search)
	})

	t.Run("a search stays in force as rows arrive and change", func(t *testing.T) {
		gui.TkSync(func() { tab.search_entry.SetText("bag"); tab.ApplySearchFilter("bag") })
		choose("starred", "★")
		app.AddReplaceResults(item("chatty", "wowi", "", true), item("bagger", "wowi", "", false), item("bags4", "wowi", "", true)).Wait()
		assert.Equal(t, []string{"bagnon", "bags4", "bagsy"}, shown())
		app.AddReplaceResults(item("bagsy", "github", "", false), item("bagger", "wowi", "", true)).Wait()
		assert.Equal(t, []string{"bagger", "bagnon", "bags4"}, shown())
		gui.TkSync(tab.clear_search)
		assert.Len(t, shown(), 6)
	})

	t.Run("a button acts on the selected rows it applies to", func(t *testing.T) {
		called := [][]string{}
		buy := core.Service{ID: "buy", Label: "Buy", Accepts: &core.Accepts{Types: []reflect.Type{reflect.TypeFor[shop_item]()}, Many: true},
			Interface: core.ServiceInterface{ArgDefList: []core.ArgDef{{ID: "selected", FromSelection: true}}},
			AppliesTo: func(r core.Result) bool { return !r.Item.(shop_item).Starred },
			Fn: func(_ *core.App, args core.ServiceFnArgs) core.ServiceResult {
				names := []string{}
				switch val := args.ArgList[0].Val.(type) {
				case *core.Result:
					names = append(names, val.ID)
				case []*core.Result:
					for _, r := range val {
						names = append(names, r.ID)
					}
				}
				called = append(called, names)
				return core.ServiceResult{}
			}}
		app.RegisterService(core.ServiceGroup{NS: ns, ServiceList: []core.Service{buy}})
		app.TabPartsList = append(app.TabPartsList, core.TabParts{Tab: "shop", ServiceIDs: []string{"buy"}})
		gui.AddTabParts()
		app.AddReplaceResults(item("mapper", "wowi", "", false)).Wait()
		choose_rows := func(id_list ...string) {
			for i, id := range id_list {
				id_list[i] = "shop:" + id
			}
			tab.SelectRows(id_list...)
			gui.WaitForIdle()
		}
		label := func() (text string) {
			gui.WaitForIdle()
			gui.TkSync(func() { text = tab.button_list[0].button.Text() })
			return text
		}
		choose_rows()
		assert.Equal(t, "Buy selected", label())
		assert.False(t, tab.ButtonEnabled("buy"))

		choose_rows("bagnon") // starred, so it does not apply
		assert.False(t, tab.ButtonEnabled("buy"))

		choose_rows("bagnon", "mapster", "mapper")
		assert.Equal(t, "Buy selected (2)", label())
		assert.True(t, tab.ButtonEnabled("buy"))
		tab.PressButton("buy")
		gui.WaitForIdle()
		if assert.Len(t, called, 1) {
			assert.ElementsMatch(t, []string{"shop:mapster", "shop:mapper"}, called[0])
		}

		app.AddReplaceResults(item("mapper", "wowi", "", true)).Wait()
		assert.Equal(t, "Buy selected (1)", label(), "one no longer applies")

		gui.TkSync(func() { tab.search_entry.SetText("bag"); tab.ApplySearchFilter("bag") })
		assert.Equal(t, "Buy selected", label(), "what cannot be seen is not acted on")
		gui.TkSync(tab.clear_search)
		assert.Equal(t, "Buy selected (1)", label())
	})

	t.Run("nothing matches", func(t *testing.T) {
		assert.Equal(t, "", tab.MessageShown())
		gui.TkSync(func() { tab.search_entry.SetText("zzz"); tab.ApplySearchFilter("zzz") })
		assert.Equal(t, "Nothing found", tab.MessageShown())
		app.AddReplaceResults(item("zzz", "wowi", "", true)).Wait()
		gui.WaitForIdle()
		assert.Equal(t, "", tab.MessageShown())
		choose("host", "github")
		assert.Equal(t, "Nothing found", tab.MessageShown())
		app.RemoveResults(func(r core.Result) bool { return r.NS == ns }).Wait()
		gui.WaitForIdle()
		assert.Equal(t, "Nothing here", tab.MessageShown())
		gui.TkSync(tab.clear_search)
	})
}

// 6,139 rows arriving, the size of the short catalogue, with and without a search in force.
func Benchmark_load_during_search(b *testing.B) {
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
	gui.AddTab("load", func(core.Result) bool { return true })
	tab := gui.GetTab("load")
	tab.SetColumnAttrs(fitting_columns())
	tab.SetSearchFilter(func(text string, row map[string]string) bool {
		return strings.Contains(row[core.ITEM_FIELD_NAME], text)
	})
	gui.Show()
	for _, text := range []string{"", "addon-07"} {
		b.Run(fmt.Sprintf("searching for %q", text), func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				app.RemoveResults(func(core.Result) bool { return true }).Wait()
				gui.WaitForIdle()
				gui.TkSync(func() { tab.search_entry.SetText(text); tab.ApplySearchFilter(text) })
				b.StartTimer()
				app.AddReplaceResults(fitting_results("load", 6139, "a description")...).Wait()
				gui.WaitForIdle()
			}
		})
	}
}
