package ui

import (
	"bw/core"
	"encoding/json"
	"fmt"
	"log/slog"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/visualfc/atk/tk"
)

// the side panel showing a row's item as it is, with what can be done to it.
// it knows only the ID of the row's result, and reads the item each time it is drawn.

const (
	props_col_name  = "name"
	props_col_value = "value"

	props_width_px       = 500 // wide enough for a name and a web address
	props_buttons_in_row = 3
)

// the widgets of an open Properties panel. everything here belongs to the Tk thread.
type properties_view struct {
	title    *tk.Label // "EveryAddon"
	kind     *tk.Label // "strongbox.Addon"
	buttons  *tk.GridLayout
	btn_list []*tk.Button // those in `buttons`, in order
	tree     *GUITablelist
	path_idx map[string]string // full key => path
	links    map[string]string // full key => the link its value is
	drawn_id string            // the result drawn last
	drawing  bool              // rows are being added, so an expand or collapse is not the user's
}

// returns the path of the value `name` below the value at `parent`. kept when the item is drawn
// again, so the values the user expanded stay expanded.
func raw_path(parent string, name string) string {
	return parent + "\x1f" + name
}

// destroys everything in the side panel of `tab` but its close button.
// must be called on the Tk thread.
func (tab *GUITab) empty_details() {
	tab.properties = nil
	for _, widget := range tab.details_widj.Children() {
		tk.DestroyWidget(widget)
	}
}

// opens Properties for the result `id`, in place of any form.
// must be called on the Tk thread.
func (tab *GUITab) OpenProperties(id string) {
	tab.properties_open = true
	tab.properties_id = id
	tab.GUIForm = nil
	tab.show_properties()
}

// puts an empty Properties panel in the side panel, then draws the item in it.
// must be called on the Tk thread.
func (tab *GUITab) show_properties() {
	tab.empty_details()
	body := tk.NewVPackLayout(tab.details_widj)
	view := &properties_view{
		title:    tk.NewLabel(body, ""),
		kind:     tk.NewLabel(body, ""),
		buttons:  tk.NewGridLayout(body),
		tree:     new_gui_tablelist(body),
		path_idx: map[string]string{},
		links:    map[string]string{},
	}
	view.tree.InsertColumnsEx(0, []*tk.TablelistColumn{
		tablelist_column(UIColumn{Title: props_col_name, MaxWidth: 20}),
		tablelist_column(UIColumn{Title: props_col_value, Stretch: true, MinWidth: 20}),
	})
	// a description or a log message is longer than the panel is wide
	if err := view.tree.ColumnConfigure("1", tk.WidgetAttr{Key: "wrap", Value: "true"}); err != nil {
		slog.Error("failed to wrap values", "error", err)
	}
	if err := view.tree.Tablelist.SetNativeAttribute("stretch", "1"); err != nil {
		slog.Error("failed to stretch values", "error", err)
	}
	view.tree.OnExpandFnList = append(view.tree.OnExpandFnList, func(full_key string) {
		if !view.drawing {
			tab.properties_expanded.Add(view.path_idx[full_key])
		}
	})
	view.tree.OnCollapseFnList = append(view.tree.OnCollapseFnList, func(full_key string) {
		if !view.drawing {
			tab.properties_expanded.Remove(view.path_idx[full_key])
		}
	})
	view.tree.BindEvent("<ButtonRelease-1>", func(e *tk.Event) {
		if row, col := cell_at(view.tree.Tablelist, e); col == 1 {
			tab.gui.open_link(view.links[view.tree.GetFullKeys2(core.IntToString(row))])
		}
	})

	fill_x := func(widget tk.Widget) { body.AddWidgetEx(widget, tk.FillX, false, tk.AnchorWest) }
	fill_x(view.title)
	fill_x(view.kind)
	fill_x(view.buttons)
	body.AddWidgetEx(view.tree, tk.FillBoth, true, tk.AnchorWest)

	tab.properties = view
	tab.OpenDetails()
	tab.draw_properties()
	// the pane takes the width its table asks for, most of the window. the sash can be placed
	// once the pane is laid out.
	// unsafe: the script holds a widget id and a number.
	if err := tk.MainInterp().UnsafeEval(fmt.Sprintf(
		"update idletasks; %[1]s sash place 0 [expr {[winfo width %[1]s] - %[2]d}] 0", tab.paned.Id(), props_width_px)); err != nil {
		slog.Info("failed to set the width of the side panel", "error", err)
	}
}

// opens `link`, if it is one. a failure is told to the user.
// must be called on the Tk thread.
func (gui *GUIUI) open_link(link string) {
	if link == "" {
		return
	}
	if err := gui.App().OpenLink(link); err != nil {
		slog.Info("link not opened", "error", err)
		gui.ReportError("Open link", err.Error())
	}
}

// draws the item again, as it is now. does nothing when Properties is not shown.
// must be called on the Tk thread.
func (tab *GUITab) draw_properties() {
	view := tab.properties
	if view == nil {
		return
	}
	view.drawing = true
	defer func() { view.drawing = false }()

	// the number of rows scrolled past, kept when it is the same item that is drawn again
	scrolled := 0
	table_id := view.tree.Tablelist.Id()
	if view.drawn_id == tab.properties_id && len(view.path_idx) > 0 {
		// unsafe: the script holds a widget id.
		scrolled, _ = tk.MainInterp().UnsafeEvalAsInt(fmt.Sprintf("%[1]s viewablerowcount 0 [expr {[%[1]s index top] - 1}]", table_id))
	}
	view.drawn_id = tab.properties_id

	view.tree.DeleteAllItems()
	view.path_idx = map[string]string{}
	view.links = map[string]string{}
	for _, button := range view.btn_list {
		tk.DestroyWidget(button)
	}
	view.btn_list = nil

	if tab.properties_id == "" {
		view.title.SetText("Select one row")
		view.kind.SetText("")
		return
	}
	result := tab.gui.row_result(tab.properties_id)
	if result == nil {
		view.title.SetText("This item is gone")
		view.kind.SetText("")
		return
	}

	view.title.SetText(result_label(*result))
	view.kind.SetText(fmt.Sprintf("%T", result.Item))
	tab.draw_property_buttons(*result)

	value_list, err := core.RawData(result.Item)
	if err != nil {
		slog.Error("failed to read item", core.About(result.ID), "error", err)
		return
	}
	// one call for every collapsed value: each lays the table out again
	if to_collapse := view.add_values("root", "", value_list, tab.properties_expanded, tab.gui.theme.colours[colour_link]); len(to_collapse) > 0 {
		if err := view.tree.CollapseFully2(to_collapse); err != nil {
			slog.Error("failed to collapse values", "error", err)
		}
	}
	if scrolled > 0 {
		// unsafe: the script holds a widget id and a number.
		if err := tk.MainInterp().UnsafeEval(fmt.Sprintf("%s yview %d", table_id, scrolled)); err != nil {
			slog.Error("failed to scroll values", "error", err)
		}
	}
}

// adds a row for each of `value_list`, and those below them, under the row `parent_key`.
// returns the keys of the rows to collapse: adding a child expands its parent, and these have a
// path that is not in `expanded`.
func (view *properties_view) add_values(parent_key string, parent_path string, value_list []core.RawValue, expanded mapset.Set[string], link_colour string) []string {
	to_collapse := []string{}
	if len(value_list) == 0 {
		return to_collapse
	}
	row_list := [][]string{}
	for _, value := range value_list {
		row_list = append(row_list, []string{value.Name, value.Text})
	}
	for i, full_key := range view.tree.InsertChildList(parent_key, 0, row_list) {
		value := value_list[i]
		path := raw_path(parent_path, value.Name)
		view.path_idx[full_key] = path
		if _, is_link := core.LinkTarget(value.Text); is_link {
			view.links[full_key] = value.Text
			if err := view.tree.CellConfigure(full_key+",1", map[string]string{"foreground": link_colour}); err != nil {
				slog.Error("failed to colour link", "error", err)
			}
		}
		if len(value.Children) > 0 {
			to_collapse = append(to_collapse, view.add_values(full_key, path, value.Children, expanded, link_colour)...)
			if !expanded.Contains(path) {
				to_collapse = append(to_collapse, full_key)
			}
		}
	}
	return to_collapse
}

// adds a button for each service enabled for `result`, as in its context menu, and those every
// item has.
// must be called on the Tk thread.
func (tab *GUITab) draw_property_buttons(result core.Result) {
	gui, view := tab.gui, tab.properties
	add := func(label string, fn func()) {
		button := tk.NewButton(view.buttons, label)
		button.OnCommand(fn)
		num := len(view.btn_list)
		view.buttons.AddWidgetEx(button, num/props_buttons_in_row, num%props_buttons_in_row, 1, 1, tk.StickyEW)
		view.btn_list = append(view.btn_list, button)
	}
	for _, group := range core.SelectionGroups(gui.App().TypeMap, gui.App(), []core.Result{result}) {
		for _, ss := range group.ServiceList {
			if ss.Enabled {
				add(ss.Service.Label, func() { gui.InvokeSelectionService(ss.Service, []core.Result{result}) })
			}
		}
	}
	add("Show log", func() { gui.ShowLog([]core.Result{result}) })
	add("Copy as JSON", func() { gui.copy_as_json(result) })
}

// puts the item of `result` on the clipboard as indented JSON.
// must be called on the Tk thread.
func (gui *GUIUI) copy_as_json(result core.Result) {
	b, err := json.MarshalIndent(result.Item, "", "  ")
	if err == nil {
		err = tk.ClearClipboard()
	}
	if err == nil {
		err = tk.AppendToClipboard(string(b))
	}
	if err != nil {
		slog.Error("failed to copy item", core.About(result.ID), "error", err)
	}
}

// shows the row now selected in Properties, or that there is not one. when a form is in front of
// it, the row is shown once the form closes.
// when several rows are selected in quick succession only the last is drawn.
// must be called on the Tk thread.
func (tab *GUITab) follow_selection() {
	if !tab.properties_open {
		return
	}
	id := ""
	if row_list := tab.table_widj.CurSelection3(); len(row_list) == 1 {
		id = tab.FkeyItemIndex[tab.table_widj.GetFullKeys2(core.IntToString(row_list[0]))]
	}
	if id == tab.properties_id {
		return
	}
	tab.properties_id = id
	tk.Async(func() {
		if id == tab.properties_id {
			tab.draw_properties()
		}
	})
}

// hides what the side panel shows: a form, which shows Properties again when it was open before,
// or Properties.
// must be called on the Tk thread.
func (tab *GUITab) close_details() {
	if tab.GUIForm != nil {
		tab.close_form()
		return
	}
	tab.properties_open = false
	tab.empty_details()
	tab.CloseDetails()
}

// calls `close_details` when the side panel shows anything.
// must be called on the Tk thread.
func (tab *GUITab) close_details_if_open() {
	if tab.GUIForm != nil || tab.properties_open {
		tab.close_details()
	}
}

// calls `close_details` on the Tk thread, blocking until it has run.
func (tab *GUITab) CloseProperties() {
	tab.gui.TkSync(tab.close_details)
}

// returns the values Properties shows, those inside collapsed ones too, or nil when it is not
// shown.
func (tab *GUITab) PropertyValues() []string {
	var value_list []string
	tab.gui.TkSync(func() {
		if tab.properties != nil {
			value_list = tab.properties.tree.GetCells("0,1", "end,1", tk.TABLELIST_ROW_STATE_ALL)
		}
	})
	return value_list
}
