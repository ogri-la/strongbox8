package ui

import (
	"bw/core"
	"fmt"
	"log/slog"

	"github.com/visualfc/atk/tk"
)

// a button that calls a service.
type service_button struct {
	service core.Service
	button  *tk.Button
	enabled bool
	items   []core.Result // the selected rows it acts on, for a service that accepts items
}

// adds what the started providers declare for tabs, see `core.Provider.Tabs`. calling it again
// replaces what was added.
// a tab or service that does not exist is logged and left out.
func (gui *GUIUI) AddTabParts() {
	gui.TkSync(func() {
		for _, tab := range gui.TabList {
			for _, sb := range tab.button_list {
				tk.DestroyWidget(sb.button)
			}
			tab.button_list = nil
			tab.remove_filters()
			tab.no_rows_message, tab.no_match_message = "", ""
		}
		for _, parts := range gui.App().TabPartsList {
			tab := gui.GetTab(parts.Tab)
			if tab == nil {
				slog.Warn("provider adds to a tab that does not exist", "tab", parts.Tab)
				continue
			}
			for _, service_id := range parts.ServiceIDs {
				tab.add_service_button(service_id)
			}
			tab.add_filters(parts.FilterList)
			if parts.EmptyMessage != "" {
				tab.no_rows_message = parts.EmptyMessage
			}
			if parts.NoMatchMessage != "" {
				tab.no_match_message = parts.NoMatchMessage
			}
			tab.draw_empty_message()
		}
		gui.update_buttons()
	})
}

// returns the label of a button for `service` that acts on `count` selected rows:
// "Install selected (3)", or "Install selected" when there are none.
func selection_label(service core.Service, count int) string {
	if count == 0 {
		return service.Label + " selected"
	}
	return fmt.Sprintf("%s selected (%d)", service.Label, count)
}

// returns the results of the selected rows, but those hidden by a search.
// must be called on the Tk thread.
func (tab *GUITab) selected_results() []core.Result {
	id := tab.table_widj.Tablelist.Id()
	// unsafe: the script holds a widget id.
	fkey_list, err := tk.MainInterp().UnsafeEvalAsStringList(fmt.Sprintf("%[1]s getfullkeys [%[1]s curselection]", id))
	if err != nil {
		slog.Error("failed to read the selection", "tab", tab.title, "error", err)
		return nil
	}
	selected := []core.Result{}
	for _, fkey := range fkey_list {
		if tab.hidden_rows.Contains(fkey) {
			continue
		}
		if result := tab.gui.row_result(tab.FkeyItemIndex[fkey]); result != nil {
			selected = append(selected, *result)
		}
	}
	return selected
}

// adds a button for the service `service_id` at the right end of the search bar.
// must be called on the Tk thread.
func (tab *GUITab) add_service_button(service_id string) {
	gui := tab.gui
	service, err := gui.App().FindService(service_id)
	if err != nil {
		slog.Warn("provider adds a button for a service that does not exist", "tab", tab.title, "service", service_id)
		return
	}
	button := tk.NewButton(tab.search_bar, service.Label)
	sb := &service_button{service: service, button: button}
	button.OnCommand(func() {
		if service.Accepts != nil {
			gui.InvokeSelectionService(service, sb.items)
			return
		}
		gui.invoke_service(service)
	})
	button.SetState(tk.StateDisable)
	if service.Accepts != nil {
		button.SetText(selection_label(service, 0))
	}
	// packed directly: a pack layout puts everything on one side
	if err := tk.Pack(button, tk.PackAttrInMaster(tab.search_bar), tk.PackAttrSideRight(), tk.PackAttrPadx(4)); err != nil {
		slog.Error("failed to add button", "tab", tab.title, "service", service_id, "error", err)
	}
	tab.button_list = append(tab.button_list, sb)
}

// enables the buttons whose services apply and disables the rest.
// must be called on the Tk thread.
func (gui *GUIUI) update_buttons() {
	for _, tab := range gui.TabList {
		for _, sb := range tab.button_list {
			var enabled bool
			if sb.service.Accepts != nil {
				before := len(sb.items)
				sb.items = sb.service.SelectionOf(gui.App(), tab.selected_results())
				enabled = len(sb.items) > 0
				if len(sb.items) != before {
					sb.button.SetText(selection_label(sb.service, len(sb.items)))
				}
			} else {
				enabled = sb.service.IsApplicable(gui.App(), nil)
			}
			if enabled == sb.enabled {
				continue
			}
			sb.enabled = enabled
			state := tk.StateDisable
			if enabled {
				state = tk.StateNormal
			}
			sb.button.SetState(state)
		}
	}
}

// returns `true` when the tab has a button for the service `service_id` and it is enabled.
func (tab *GUITab) ButtonEnabled(service_id string) bool {
	enabled := false
	tab.gui.TkSync(func() {
		for _, sb := range tab.button_list {
			enabled = enabled || (sb.service.ID == service_id && sb.enabled)
		}
	})
	return enabled
}

// selects the rows of the results `id_list`, and no others.
func (tab *GUITab) SelectRows(id_list ...string) {
	tab.gui.TkSync(func() {
		tab.table_widj.SelectionClearRange("0", "end")
		for _, id := range id_list {
			if fkey, present := tab.ItemFkeyIndex[id]; present {
				tab.table_widj.SelectionSet(fkey)
			}
		}
		tab.gui.queue_update_buttons() // the event for a click does this
	})
}

// presses the tab's button for the service `service_id`. does nothing when it is disabled.
func (tab *GUITab) PressButton(service_id string) {
	tab.gui.TkSync(func() {
		for _, sb := range tab.button_list {
			if sb.service.ID == service_id {
				sb.button.Invoke()
			}
		}
	})
}

// returns the message shown over the tab's empty table, or "" when none is.
func (tab *GUITab) MessageShown() string {
	text := ""
	tab.gui.TkSync(func() {
		if tab.empty_message_shown {
			text = tab.empty_message.Text()
		}
	})
	return text
}

// updates the buttons soon. calls made before that are answered by the one update.
func (gui *GUIUI) queue_update_buttons() {
	if gui.buttons_queued.Swap(true) {
		return
	}
	tk.Async(func() {
		gui.buttons_queued.Store(false)
		gui.update_buttons()
	})
}

// puts the tab's message above the lines between the table's columns, on the table's background.
// must be called on the Tk thread.
func (tab *GUITab) raise_empty_message() {
	if !tab.empty_message_shown {
		return
	}
	// unsafe: the script holds widget ids.
	err := tk.MainInterp().UnsafeEval(fmt.Sprintf("%[1]s configure -background [%[2]s cget -background]; raise %[1]s", tab.empty_message.Id(), tab.table_widj.Tablelist.Id()))
	if err != nil {
		slog.Error("failed to raise a message", "tab", tab.title, "error", err)
	}
}

// shows the tab's message for a table with no rows, or for one with no row that matches the search and
// filters, and hides it otherwise.
// must be called on the Tk thread.
func (tab *GUITab) draw_empty_message() {
	text := ""
	if len(tab.row_cells) == 0 {
		text = tab.no_rows_message
	} else if tab.hidden_rows.Cardinality() == len(tab.row_cells) {
		text = tab.no_match_message
	}
	if text != "" && text != tab.empty_message.Text() {
		tab.empty_message.SetText(text)
	}
	wanted := text != ""
	if wanted == tab.empty_message_shown {
		return
	}
	tab.empty_message_shown = wanted
	var err error
	if wanted {
		err = tk.Place(tab.empty_message, tk.PlaceAttrInMaster(tab.table_widj.Tablelist),
			tk.PlaceAttrRelX(0.5), tk.PlaceAttrRelY(0.4), tk.PlaceAttrAnchor(tk.AnchorCenter))
		tab.raise_empty_message()
	} else {
		err = tk.PlaceRemove(tab.empty_message)
	}
	if err != nil {
		slog.Error("failed to show or hide a message", "tab", tab.title, "error", err)
	}
}

// brings the tab `search.Tab` to the front and searches it for `search.Text`, with its filters cleared.
// a tab that does not exist, or has no search, is logged and nothing changes.
// must be called on the Tk thread.
func (gui *GUIUI) search_tab(search core.TabSearch) {
	tab := gui.GetTab(search.Tab)
	if tab == nil || tab.search_fn == nil {
		slog.Error("no such tab to search", "tab", search.Tab)
		return
	}
	gui.set_active_tab(search.Tab)
	tab.reset_search()
	tab.search_entry.SetText(search.Text)
	tab.filters_changed()
}
