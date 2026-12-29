package ui

import (
	"bw/core"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/visualfc/atk/tk"
)

// showing the app's log: the log tab, the counts on rows and in the status bar.
// the log is a list kept by the app, see `core.App.Log`. nothing here changes a result.

// the message each Tk script is logged with, at DEBUG.
const TK_SCRIPT_MESSAGE = "tk"

const (
	log_col_time    = "time"
	log_col_level   = "level"
	log_col_about   = "about"
	log_col_message = "message"
	log_col_details = "details"
	log_col_item_id = "item-id"
)

var NS_LOG = core.MakeNS("bw", "ui", "log")

// a log message as a row of the log tab.
type log_row struct {
	item  core.LogItem
	about string // the name of the result the message is about
}

var _ core.ItemInfo = log_row{}
var _ core.SortableItem = log_row{}

// returns the name of `level` as it is shown and searched for.
func level_name(level slog.Level) string {
	return strings.ToLower(level.String()) // "warn"
}

func (lr log_row) ItemKeys() []string {
	return []string{log_col_time, log_col_level, log_col_about, log_col_message, log_col_details, log_col_item_id}
}

func (lr log_row) ItemMap() map[string]string {
	return map[string]string{
		log_col_time:    lr.item.Time.Format(time.TimeOnly),
		log_col_level:   level_name(lr.item.Level),
		log_col_about:   lr.about,
		log_col_message: lr.item.Message,
		log_col_details: lr.item.Meta.Details,
		log_col_item_id: lr.item.Meta.ItemID,
	}
}

func (lr log_row) ItemSortMap() map[string]string {
	return map[string]string{
		log_col_time:  core.SortableInt(int64(lr.item.ID)),
		log_col_level: core.SortableInt(int64(lr.item.Level - slog.LevelDebug)),
	}
}

// the message and what is known about it.
func (lr log_row) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Time    time.Time
		Level   string
		About   string
		ItemID  string
		Message string
		Details string
	}{lr.item.Time, level_name(lr.item.Level), lr.about, lr.item.Meta.ItemID, lr.item.Message, lr.item.Meta.Details})
}

func (lr log_row) ItemHasChildren() core.ITEM_CHILDREN_LOAD { return core.ITEM_CHILDREN_LOAD_FALSE }

func (lr log_row) ItemChildren(*core.App) []core.Result { return nil }

// returns the columns of the log tab.
func log_columns() []UIColumn {
	return []UIColumn{
		{Title: log_col_time},
		{Title: log_col_level},
		{Title: log_col_about, MaxWidth: 30},
		{Title: log_col_message, MaxWidth: 100},
		{Title: log_col_details, Stretch: true, MinWidth: 20, MaxWidth: 200},
		{Title: log_col_item_id, Hidden: true},
	}
}

// returns the ID of the row showing `item`.
func log_row_id(item core.LogItem) string {
	return fmt.Sprintf("log:%d", item.ID)
}

// --- what is shown

// a level the user can choose to see messages from.
type log_level_choice struct {
	level slog.Level
	name  string
}

var log_level_choices = []log_level_choice{
	{slog.LevelDebug, "all"},
	{slog.LevelWarn, "warnings"},
	{slog.LevelError, "errors"},
}

// what the log tab is limited to.
type log_view struct {
	level   slog.Level         // messages at this level and above
	item_id mapset.Set[string] // messages about these results. nil is every message
	label   string             // what `item_id` is, to show the user
}

// returns `true` when `view` includes messages about the result `item_id`.
func (view log_view) includes(item_id string) bool {
	return view.item_id == nil || view.item_id.Contains(item_id)
}

// returns the function deciding which rows of the log tab are shown for `view`: those it
// includes with the search text in any visible column, compared case-insensitively.
func log_filter(view log_view) SearchFilter {
	hidden := mapset.NewSet[string]()
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		if level < view.level {
			hidden.Add(level_name(level))
		}
	}
	return func(input string, row map[string]string) bool {
		if hidden.Contains(row[log_col_level]) || !view.includes(row[log_col_item_id]) {
			return false
		}
		needle := strings.ToLower(strings.TrimSpace(input))
		for _, col := range []string{log_col_time, log_col_level, log_col_about, log_col_message, log_col_details} {
			if strings.Contains(strings.ToLower(row[col]), needle) {
				return true
			}
		}
		return false
	}
}

// returns the text of each choice in `log_level_choices`, with the number of messages in
// `item_list` it shows: "warnings (3)".
func log_level_labels(item_list []core.LogItem, view log_view) []string {
	label_list := []string{}
	for _, choice := range log_level_choices {
		num := 0
		for _, item := range item_list {
			if item.Level >= choice.level && view.includes(item.Meta.ItemID) {
				num++
			}
		}
		label_list = append(label_list, fmt.Sprintf("%s (%d)", choice.name, num))
	}
	return label_list
}

// returns `counts`, by result ID, with the counts of each result added to every result above it.
// `parent` returns the ID of a result's parent, or "" when it has none.
func roll_up_counts(counts map[string]core.LogCount, parent func(id string) string) map[string]core.LogCount {
	out := map[string]core.LogCount{}
	for id, count := range counts {
		seen := mapset.NewSet[string]() // a result cannot be above itself
		for id != "" && seen.Add(id) {
			out[id] = out[id].Add(count)
			id = parent(id)
		}
	}
	return out
}

// returns the name to show for `result`: its "name" field, or its ID when it has none.
func result_label(result core.Result) string {
	if _, is_log_row := result.Item.(log_row); is_log_row {
		return "log message"
	}
	if result.Item != nil && core.HasItemInfo(result.Item) {
		if name := result.Item.(core.ItemInfo).ItemMap()[core.ITEM_FIELD_NAME]; name != "" {
			return name
		}
	}
	return result.ID
}

// --- the log tab's widgets

// the log tab and what it needs besides a table.
// everything here belongs to the Tk thread.
type log_pane struct {
	tab        *GUITab
	view       log_view
	radio_list *tk.RadioGroup // one per `log_level_choices`
	bar        *tk.PackLayout // holds the search box, the choices, and what the tab is limited to
	limit      *tk.Label      // "only: EveryAddon"
	show_all   *tk.Button
	limited    bool                   // `limit` and `show_all` are shown
	result_idx map[string]core.Result // row ID => the row's result. these are not in the app's state
	unnamed    map[string]string      // row ID => the ID of the result it is about, whose name is not known yet
	last_id    uint64                 // the newest message with a row
	stopped    bool                   // an error drawing the log has ended drawing it
}

// adds `widget_list` to the end of the bar, or removes them.
// adding to a layout packs the layout itself again, to fill all the space there is. the bar is only
// as tall as what it holds.
func (pane *log_pane) change_bar(add bool, widget_list ...tk.Widget) {
	for _, widget := range widget_list {
		if add {
			pane.bar.AddWidget(widget)
		} else {
			pane.bar.RemoveWidget(widget)
		}
	}
	tk.Pack(pane.bar, tk.PackAttrFill(tk.FillX), tk.PackAttrExpand(false))
}

// logs an error drawing `tab`.
// an error drawing the log tab stops it from being drawn again: the error is itself logged, and
// drawing that would fail in the same way without end.
func (tab *GUITab) draw_error(msg string, args ...any) {
	if pane := tab.gui.log; pane != nil && pane.tab == tab && !pane.stopped {
		pane.stopped = true
		msg += ". the log tab has stopped, see the terminal"
	}
	slog.Error(msg, args...)
}

// adds a tab titled `title` showing the app's log, newest message first.
func (gui *GUIUI) AddLogTab(title string) {
	gui.AddTab(title, func(r core.Result) bool { return r.NS == NS_LOG }) // only made here, never in state
	tab := gui.GetTab(title)
	tab.IgnoreMissingParents = true
	tab.SetColumnAttrs(log_columns())
	tab.SetSearchFilter(log_filter(log_view{level: slog.LevelDebug}))

	gui.TkSync(func() {
		pane := &log_pane{
			tab:        tab,
			bar:        tab.search_bar,
			radio_list: tk.NewRadioGroup(),
			result_idx: map[string]core.Result{},
			unnamed:    map[string]string{},
			view:       log_view{level: slog.LevelDebug},
		}
		for i, text := range log_level_labels(nil, pane.view) {
			pane.change_bar(true, pane.radio_list.AddNewRadio(pane.bar, text, i))
		}
		pane.radio_list.SetCheckedIndex(0)
		pane.radio_list.OnRadioChanged(func() {
			view := pane.view
			view.level = log_level_choices[pane.radio_list.CheckedIndex()].level
			gui.set_log_view(view)
		})
		pane.limit = tk.NewLabel(pane.bar, "")
		pane.show_all = tk.NewButton(pane.bar, "Show all")
		pane.show_all.OnCommand(func() {
			gui.set_log_view(log_view{level: pane.view.level})
		})
		gui.log = pane
		gui.draw_log()
	})
}

// limits the log tab to `view`, keeping the search text.
// must be called on the Tk thread.
func (gui *GUIUI) set_log_view(view log_view) {
	pane := gui.log
	pane.view = view
	pane.tab.search_fn = log_filter(view)
	pane.tab.ApplySearchFilter(pane.tab.search_entry.Text())
	pane.radio_list.SetCheckedIndex(slices.IndexFunc(log_level_choices, func(choice log_level_choice) bool {
		return choice.level == view.level
	}))
	pane.limit.SetText("only: " + view.label)
	if limited := view.item_id != nil; limited != pane.limited {
		pane.limited = limited
		pane.change_bar(limited, pane.limit, pane.show_all)
	}
	gui.label_log_choices(gui.App().Log())
}

// updates the number of messages each level choice has.
// must be called on the Tk thread.
func (gui *GUIUI) label_log_choices(item_list []core.LogItem) {
	for i, text := range log_level_labels(item_list, gui.log.view) {
		gui.log.radio_list.RadioList()[i].SetText(text)
	}
}

// brings the log tab to the front, limited to messages at `level` and above.
// must be called on the Tk thread.
func (gui *GUIUI) ShowLogLevel(level slog.Level) {
	if gui.log == nil {
		return
	}
	gui.set_log_view(log_view{level: level})
	gui.set_active_tab(gui.log.tab.title)
}

// brings the log tab to the front, limited to messages about the `selected` results and those
// below them. a row of the log tab stands for the result its message is about.
// must be called on the Tk thread.
func (gui *GUIUI) ShowLog(selected []core.Result) {
	if gui.log == nil || len(selected) == 0 {
		return
	}
	view := log_view{level: slog.LevelDebug, item_id: mapset.NewSet[string](), label: result_label(selected[0])}
	for _, result := range selected {
		id := result.ID
		if lr, is_log_row := result.Item.(log_row); is_log_row {
			id = lr.item.Meta.ItemID
			view.label = lr.about
		}
		view.item_id.Add(id)
		if id != "" {
			view.item_id = view.item_id.Union(core.DescendentIDs(gui.App().State().GetResults(), id))
		}
	}
	if len(selected) > 1 {
		view.label = fmt.Sprintf("%d items", len(selected))
	}
	gui.set_log_view(view)
	gui.set_active_tab(gui.log.tab.title)
}

// --- drawing

// returns `true` for a DEBUG message about drawing the GUI: Tk's scripts and what is done to each
// row. there are hundreds of thousands, so they are left out of a log file.
func IsDrawMessage(r slog.Record) bool {
	if r.Level >= slog.LevelInfo {
		return false
	}
	source := r.Source()
	return r.Message == TK_SCRIPT_MESSAGE || (source != nil && strings.HasPrefix(source.Function, "bw/ui."))
}

// returns the result shown by the row `row_id` of any tab, or nil when it is gone.
// must be called on the Tk thread.
func (gui *GUIUI) row_result(row_id string) *core.Result {
	if gui.log != nil {
		if result, present := gui.log.result_idx[row_id]; present {
			return &result
		}
	}
	return gui.App().GetResult(row_id)
}

// returns the name of the result `item_id`, and whether it is known. a message may be logged
// before the result it is about is in state.
func (gui *GUIUI) about_label(item_id string) (string, bool) {
	if item_id == "" {
		return "application", true
	}
	if result := gui.App().GetResult(item_id); result != nil {
		return result_label(*result), true
	}
	return "", false
}

// returns the text colour tag for a message at `level`.
func log_tags(level slog.Level) mapset.Set[core.Tag] {
	switch {
	case level >= slog.LevelError:
		return mapset.NewSet(core.TAG_ERROR)
	case level >= slog.LevelWarn:
		return mapset.NewSet(core.TAG_WARNING)
	}
	return mapset.NewSet[core.Tag]()
}

// adds rows for new messages to the log tab and deletes those of messages no longer kept.
// must be called on the Tk thread.
func (gui *GUIUI) draw_log_rows() {
	pane := gui.log
	item_list := gui.App().Log()
	if len(item_list) == 0 {
		return
	}

	// rows are inserted at the top in the order given, so the newest is first
	snapshot := map[string]core.Result{}
	id_list := []string{}
	for _, item := range slices.Backward(item_list) {
		if item.ID <= pane.last_id {
			break
		}
		label, known := gui.about_label(item.Meta.ItemID)
		row_id := log_row_id(item)
		if !known {
			pane.unnamed[row_id] = item.Meta.ItemID
		}
		result := core.MakeResult(NS_LOG, log_row{item: item, about: label}, row_id)
		result.Tags = log_tags(item.Level)
		pane.result_idx[row_id] = result
		snapshot[row_id] = result
		id_list = append(id_list, row_id)
	}
	pane.last_id = item_list[len(item_list)-1].ID
	add_row_to_tree(gui, pane.tab, snapshot, id_list...)

	if len(pane.result_idx) > len(item_list) {
		kept := mapset.NewThreadUnsafeSetWithSize[string](len(item_list))
		for _, item := range item_list {
			kept.Add(log_row_id(item))
		}
		for row_id := range maps.Clone(pane.result_idx) {
			if !kept.Contains(row_id) {
				delete(pane.result_idx, row_id)
				delete(pane.unnamed, row_id)
				delete_row_in_tree_sync(pane.tab, row_id)
				if row_id == pane.tab.properties_id {
					pane.tab.draw_properties()
				}
			}
		}
	}
	pane.tab.ApplySearchFilter(pane.tab.search_entry.Text())
	pane.tab.sort_again()
	gui.label_log_choices(item_list)
}

// names the results in the log tab whose names were not known when their rows were added.
// must be called on the Tk thread.
func (gui *GUIUI) name_log_rows() {
	if gui.log == nil || gui.log.stopped {
		return
	}
	for row_id, item_id := range maps.Clone(gui.log.unnamed) {
		label, known := gui.about_label(item_id)
		if !known {
			continue
		}
		delete(gui.log.unnamed, row_id)
		result := gui.log.result_idx[row_id]
		result.Item = log_row{item: result.Item.(log_row).item, about: label}
		gui.log.result_idx[row_id] = result
		set_cell(gui.log.tab, row_id, log_col_about, label, "")
	}
}

// sets the text of one cell of the row for the result `id`, when `tab` has the row and column. an
// empty `sort_value` sorts the cell by its text.
// must be called on the Tk thread.
func set_cell(tab *GUITab, id string, title string, text string, sort_value string) {
	fkey, present := tab.ItemFkeyIndex[id]
	if !present || !slices.ContainsFunc(tab.column_list, func(col UIColumn) bool { return col.Title == title }) {
		return
	}
	tree := tab.table_widj.Tablelist
	idx := core.IntToString(slices.Index(known_columns(tree), title))
	value := cell_value(text, sort_value, tab.sortable_titles.Contains(title))
	if slices.ContainsFunc(tab.known_layout.Sort, func(col SortColumn) bool { return col.Column == title }) {
		current, err := tree.CellCGet(fkey+","+idx, "-text")
		tab.needs_sort = tab.needs_sort || err != nil || current != value
	}
	if err := tree.CellConfigure(fkey+","+idx, map[string]string{"text": value}); err != nil {
		tab.draw_error("failed to set cell", "id", id, "column", title, "error", err)
		return
	}
	cells := maps.Clone(tab.row_cells[fkey]) // a search may be reading the old one
	cells[title] = text
	tab.row_cells[fkey] = cells
}

// counts the log again and updates the status bar and every row whose count changed.
// must be called on the Tk thread.
func (gui *GUIUI) draw_counts() {
	by_id, total := gui.App().LogCounts()
	state := gui.App().State()
	row_counts := roll_up_counts(by_id, func(id string) string {
		result, err := state.GetResult(id)
		if err != nil {
			return ""
		}
		return result.ParentID
	})
	changed := mapset.NewThreadUnsafeSet[string]()
	for _, idx := range []map[string]core.LogCount{row_counts, gui.row_counts} {
		for id := range idx {
			if row_counts[id].String() != gui.row_counts[id].String() {
				changed.Add(id)
			}
		}
	}
	gui.row_counts = row_counts
	for _, tab := range gui.TabList {
		for _, id := range changed.ToSlice() {
			tab.draw_status(id)
		}
		tab.sort_again()
	}
	gui.log_total = total
	gui.mw.log_count.SetText(total.String())
}

// updates everything that shows the log.
// must be called on the Tk thread.
func (gui *GUIUI) draw_log() {
	version := gui.App().LogVersion() // read first: a later change is drawn again
	gui.draw_counts()
	if gui.log != nil && !gui.log.stopped {
		gui.draw_log_rows()
		gui.name_log_rows()
	}
	gui.log_drawn.Store(version)
}

// draws the log soon. calls made before it is drawn are answered by the one drawing.
// does nothing until there is a window, which draws the log as it opens.
func (gui *GUIUI) queue_draw_log() {
	if !gui.has_window.Load() || gui.log_queued.Swap(true) {
		return
	}
	tk.Async(func() {
		gui.log_queued.Store(false)
		gui.draw_log()
	})
}

// returns `true` when everything logged so far is shown.
func (gui *GUIUI) log_caught_up() bool {
	return !gui.has_window.Load() || gui.log_drawn.Load() >= gui.App().LogVersion()
}

// opens the log at the most severe level counted in the status bar.
// must be called on the Tk thread.
func (gui *GUIUI) open_counted_log() {
	level := slog.LevelWarn
	if gui.log_total.Error > 0 {
		level = slog.LevelError
	}
	gui.ShowLogLevel(level)
}
