package ui

import (
	"bw/core"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/visualfc/atk/tk"
)

// what is known about a row's status, apart from the log and the running jobs.
type row_status struct {
	known     bool // the provider has a status for the row
	mark_list []core.StatusMark
}

const (
	symbol_ok       = "✔"
	symbol_errors   = "✖"
	symbol_warnings = "⚠"
)

// returns the text of a status cell: errors and warnings, or a tick when there are none, then the
// provider's marks.
//
//	"✖ 1 ⚠ 2 ⚪"
//	"✔ ↦"
func status_symbols(count core.LogCount, status row_status) string {
	bits := []string{}
	if count.Error > 0 {
		bits = append(bits, fmt.Sprintf("%s %d", symbol_errors, count.Error))
	}
	if count.Warn > 0 {
		bits = append(bits, fmt.Sprintf("%s %d", symbol_warnings, count.Warn))
	}
	if len(bits) == 0 && status.known {
		bits = append(bits, symbol_ok)
	}
	for _, mark := range status.mark_list {
		bits = append(bits, mark.Symbol)
	}
	return strings.Join(bits, " ")
}

// returns what `status_symbols` says, in words: "1 error, 2 warnings, ignored".
func status_words(count core.LogCount, status row_status) string {
	bits := []string{}
	if text := count.String(); text != "" {
		bits = append(bits, text)
	} else if status.known {
		bits = append(bits, "no problems")
	}
	for _, mark := range status.mark_list {
		bits = append(bits, mark.Text)
	}
	return strings.Join(bits, ", ")
}

// returns text that sorts rows with the most errors first, then those with the most warnings, then
// those with a status, then the rest.
func status_sort_value(count core.LogCount, status row_status) string {
	const per_error = core.LOG_MAX + 1 // more than there can be warnings
	badness := int64(count.Error)*per_error + int64(count.Warn)
	rest := int64(0)
	if status.known {
		rest = 1
	}
	return core.SortableInt((per_error*per_error-badness)*2 - rest)
}

// returns the progress of `job` in words: "downloading, 40%".
func progress_words(job core.JobInfo) string {
	switch percent := job.Percent(); {
	case job.Done == 0 && job.Total == 0:
		return job.Name + ", waiting"
	case percent < 0:
		return job.Name
	default:
		return fmt.Sprintf("%s, %d%%", job.Name, percent)
	}
}

// --- clicks

// a cell, by the title of its column.
type cell_ref struct {
	fkey  string // full key of its row
	title string
}

// returns the row and column numbers of the cell of `tree` at the pointer when `e` happened. each
// is negative when there is none.
// must be called on the Tk thread.
func cell_at(tree *tk.Tablelist, e *tk.Event) (int, int) {
	id := tree.Id()
	// unsafe: the script holds a widget id and numbers.
	cell, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(
		"%s containingcell [expr {%d - [winfo rootx %s]}] [expr {%d - [winfo rooty %s]}]", id, e.GlobalPosX, id, e.GlobalPosY, id))
	if err != nil {
		slog.Error("failed to find the cell clicked", "error", err)
		return -1, -1
	}
	row_text, col_text, _ := strings.Cut(cell, ",") // "3,1", or "-1,-1" when there is none
	row, row_err := strconv.Atoi(row_text)
	col, col_err := strconv.Atoi(col_text)
	if row_err != nil || col_err != nil {
		return -1, -1
	}
	return row, col
}

// returns the cell under the pointer when `e` happened, or an empty one when there is none. the arrow
// that expands a row is in one of its cells and does not count as it.
// must be called on the Tk thread.
func (tab *GUITab) cell_clicked(e *tk.Event) cell_ref {
	// unsafe: the script holds numbers.
	widget, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("winfo containing %d %d", e.GlobalPosX, e.GlobalPosY))
	if err != nil || strings.Contains(widget, ".ind_") { // tablelist's name for the arrow
		return cell_ref{}
	}
	row, col := cell_at(tab.table_widj.Tablelist, e)
	known := known_columns(tab.table_widj.Tablelist)
	if row < 0 || col < 0 || col >= len(known) {
		return cell_ref{}
	}
	return cell_ref{fkey: tab.table_widj.GetFullKeys2(core.IntToString(row)), title: known[col]}
}

// does what a click on `cell`, at `x`, `y` on the screen, does: opens Properties for a status, lists the
// values to filter by, or calls the first of the column's services that applies to the row, whatever
// else is selected.
// must be called on the Tk thread.
func (tab *GUITab) click_cell(cell cell_ref, x int, y int) {
	id, present := tab.FkeyItemIndex[cell.fkey]
	if !present {
		return
	}
	if cell.title == core.COLUMN_STATUS {
		tab.OpenProperties(id)
		return
	}
	idx := slices.IndexFunc(tab.column_list, func(col UIColumn) bool { return col.Title == cell.title })
	if idx < 0 {
		return
	}
	if filter_tab := tab.column_list[idx].FilterTab; filter_tab != "" {
		tab.open_value_menu(cell.fkey, cell.title, filter_tab, x, y)
		return
	}
	if len(tab.column_list[idx].ServiceIDs) == 0 {
		return
	}
	result := tab.gui.row_result(id)
	if result == nil {
		return
	}
	enabled := map[string]core.Service{} // service ID => the service
	for _, group := range core.SelectionGroups(tab.gui.App().TypeMap, tab.gui.App(), []core.Result{*result}) {
		for _, ss := range group.ServiceList {
			if len(ss.Service.SelectionOf(tab.gui.App(), group.Items)) > 0 {
				enabled[ss.Service.ID] = ss.Service
			}
		}
	}
	for _, service_id := range tab.column_list[idx].ServiceIDs {
		if service, applies := enabled[service_id]; applies {
			tab.gui.InvokeSelectionService(service, []core.Result{*result})
			return
		}
	}
}

// the bits of an event's state for the Shift and Control keys. a click with either selects rows.
const event_state_selecting = 1 | 4

// follows clicks on the cells of the tab's table, and the pointer resting on them.
// must be called on the Tk thread, once.
func (tab *GUITab) bind_cells() {
	pressed := cell_ref{}
	err := tab.table_widj.BindEvent("<Button-1>", func(e *tk.Event) {
		tab.gui.hide_tooltip()
		pressed = cell_ref{}
		if state, _ := strconv.Atoi(e.State); state&event_state_selecting == 0 {
			pressed = tab.cell_clicked(e)
		}
	})
	if err == nil {
		err = tab.table_widj.BindEvent("<ButtonRelease-1>", func(e *tk.Event) {
			// a double click has two releases and one press
			cell := pressed
			pressed = cell_ref{}
			if cell.fkey != "" && cell == tab.cell_clicked(e) {
				tab.click_cell(cell, e.GlobalPosX, e.GlobalPosY)
			}
		})
	}
	// scrolling moves the cell from under the pointer
	for _, event := range []string{"<Button-4>", "<Button-5>", "<MouseWheel>"} {
		if err == nil {
			err = tab.table_widj.BindEvent(event, func(*tk.Event) { tab.gui.hide_tooltip() })
		}
	}
	if err != nil {
		slog.Error("failed to follow clicks on the table", "error", err)
	}
	tab.bind_tooltips()
}

// --- tooltips

// returns the text to show when the pointer rests on `cell`, or "" for none.
// must be called on the Tk thread.
func (tab *GUITab) tooltip_text(cell cell_ref) string {
	id, present := tab.FkeyItemIndex[cell.fkey]
	if !present {
		return ""
	}
	if cell.title == core.COLUMN_STATUS {
		if job, running := tab.gui.item_jobs[id]; running {
			return progress_words(job)
		}
		return status_words(tab.gui.row_counts[id], tab.row_statuses[id])
	}
	idx := slices.IndexFunc(tab.column_list, func(col UIColumn) bool { return col.Title == cell.title })
	if idx < 0 || tab.column_list[idx].TooltipFn == nil {
		return ""
	}
	result := tab.gui.row_result(id)
	if result == nil {
		return ""
	}
	return tab.column_list[idx].TooltipFn(*result)
}

// hides the tooltip, if one is shown or about to be.
// must be called on the Tk thread.
func (gui *GUIUI) hide_tooltip() {
	if gui.tooltip_cell == (cell_ref{}) {
		return
	}
	gui.tooltip_cell = cell_ref{}
	// unsafe: the script is a constant.
	if err := tk.MainInterp().UnsafeEval("::bw::tooltip::cancel"); err != nil {
		slog.Error("failed to hide a tooltip", "error", err)
	}
}

// shows the text of a cell of the tab's table when the pointer rests on it.
// must be called on the Tk thread, once.
func (tab *GUITab) bind_tooltips() {
	id := tab.table_widj.Tablelist.Id()
	name := "::bw::tooltip_add" + id
	// tablelist calls this as the pointer enters a cell, with the table, row and column
	_, err := tk.MainInterp().CreateAction(name, func(args []string) {
		if len(args) != 3 {
			return
		}
		col, err := strconv.Atoi(args[2])
		known := known_columns(tab.table_widj.Tablelist)
		row, row_err := strconv.Atoi(args[1])
		if row_err != nil || err != nil || row < 0 || col >= len(known) {
			return // a heading
		}
		cell := cell_ref{fkey: tab.table_widj.GetFullKeys2(args[1]), title: known[col]}
		text := tab.tooltip_text(cell)
		if text == "" {
			return
		}
		tab.gui.tooltip_cell = cell
		// unsafe: the script holds quoted text.
		if err := tk.MainInterp().UnsafeEval("::bw::tooltip::later " + tk.Quote(text)); err != nil {
			slog.Error("failed to show a tooltip", "error", err)
		}
	})
	if err == nil {
		// unsafe: the script holds a widget id and a name made from it.
		err = tk.MainInterp().UnsafeEval(fmt.Sprintf("%s configure -tooltipaddcommand %s -tooltipdelcommand ::bw::tooltip::cancel", id, name))
	}
	if err != nil {
		slog.Error("failed to add tooltips to the table", "error", err)
	}
}

// --- status

// sets the function giving the provider's marks for a row in the status column, and whether it has
// a status at all: a row without one, a problem or a running job is blank. call it before the tab has
// rows.
func (tab *GUITab) SetStatus(fn func(core.Result) ([]core.StatusMark, bool)) {
	tab.gui.TkSync(func() { tab.status_fn = fn })
}

// returns `true` when the tab has a status column, shown or not.
func (tab *GUITab) has_status() bool {
	return slices.ContainsFunc(tab.column_list, func(col UIColumn) bool { return col.Title == core.COLUMN_STATUS })
}

// returns what the status cell of the row for the result `id` holds and the value it is sorted by.
// a cell with a progress bar holds no text.
// must be called on the Tk thread.
func (tab *GUITab) status_cell(id string) (string, string) {
	count, status := tab.gui.row_counts[id], tab.row_statuses[id]
	text := status_symbols(count, status)
	if tab.bars.Contains(id) {
		text = ""
	}
	return text, status_sort_value(count, status)
}

// puts the status of each of `row_list` in its row. their results are in `snapshot`.
// must be called on the Tk thread.
func (tab *GUITab) fill_status(row_list []Row, snapshot map[string]core.Result) {
	if !tab.has_status() {
		return
	}
	for i, row := range row_list {
		id := row.Row["id"]
		if tab.status_fn != nil {
			mark_list, known := tab.status_fn(snapshot[id])
			tab.row_statuses[id] = row_status{known: known, mark_list: mark_list}
		}
		if row.Sort == nil {
			row_list[i].Sort = map[string]string{}
		}
		row_list[i].Row[core.COLUMN_STATUS], row_list[i].Sort[core.COLUMN_STATUS] = tab.status_cell(id)
	}
}

// draws the status of the row for the result `id` again, when the tab has the row and the column.
// must be called on the Tk thread.
func (tab *GUITab) draw_status(id string) {
	if _, present := tab.ItemFkeyIndex[id]; !present || !tab.has_status() {
		return
	}
	text, sort_value := tab.status_cell(id)
	set_cell(tab, id, core.COLUMN_STATUS, text, sort_value)
}

// --- progress

// draws the running jobs: in the status bar, and as a progress bar on the row of each result that
// one is about.
// must be called on the Tk thread.
func (gui *GUIUI) draw_jobs() {
	version := gui.App().JobsVersion() // read first: a later change is drawn again
	job_list := gui.App().Jobs()
	gui.draw_status(job_list)
	gui.item_jobs = map[string]core.JobInfo{}
	for _, job := range job_list {
		if job.ItemID != "" {
			gui.item_jobs[job.ItemID] = job
		}
	}
	for _, tab := range gui.TabList {
		tab.draw_bars()
	}
	gui.jobs_drawn.Store(version)
}

// draws the status bar: the running jobs in `job_list` or what providers say, and whether a newer
// version is known.
// must be called on the Tk thread.
func (gui *GUIUI) draw_status(job_list []core.JobInfo) {
	gui.status_list = nil
	if !slices.ContainsFunc(job_list, func(job core.JobInfo) bool { return job.ItemID == "" }) {
		gui.status_list = gui.App().StatusTextList()
	}
	gui.mw.status_bar.SetText(status_text(job_list, gui.status_list))
	newer := gui.App().State().GetKeyVal("app.update-available")
	if newer != "" {
		newer = "version " + newer + " is available"
	}
	gui.mw.newer_version.SetText(newer)
}

// calls the service of the first provider that names one for what it says in the status bar.
// must be called on the Tk thread.
func (gui *GUIUI) click_status() {
	for _, status := range gui.status_list {
		if status.ServiceID == "" {
			continue
		}
		service, err := gui.App().FindService(status.ServiceID)
		if err != nil {
			slog.Error("the status bar names a service that does not exist", "service", status.ServiceID)
			continue
		}
		if service.IsApplicable(gui.App(), nil) {
			gui.invoke_service(service)
			return
		}
	}
}

// makes the progress bars of the tab match the running jobs.
// must be called on the Tk thread.
func (tab *GUITab) draw_bars() {
	if !tab.has_status() {
		return
	}
	tree := tab.table_widj.Tablelist
	col := core.IntToString(tab.column_index(core.COLUMN_STATUS))
	for _, id := range tab.bars.ToSlice() {
		if _, running := tab.gui.item_jobs[id]; running {
			continue
		}
		tab.bars.Remove(id)
		if err := tree.CellConfigure(tab.ItemFkeyIndex[id]+","+col, map[string]string{"window": ""}); err != nil {
			slog.Error("failed to remove a progress bar", core.About(id), "error", err)
		}
		tab.draw_status(id)
	}
	for id, job := range tab.gui.item_jobs {
		fkey, present := tab.ItemFkeyIndex[id]
		if !present {
			continue
		}
		cell := fkey + "," + col
		if tab.bars.Add(id) {
			tab.draw_status(id) // now without text
			if err := tree.CellConfigure(cell, map[string]string{"window": "::bw::progress::make"}); err != nil {
				slog.Error("failed to add a progress bar", core.About(id), "error", err)
				continue
			}
		}
		// unsafe: the script holds a widget id, a cell and a number.
		if err := tk.MainInterp().UnsafeEval(fmt.Sprintf("::bw::progress::set_percent %s %s %d", tree.Id(), cell, job.Percent())); err != nil {
			slog.Error("failed to update a progress bar", core.About(id), "error", err)
		}
	}
}

// draws the jobs soon. calls made before they are drawn are answered by the one drawing.
// does nothing until there is a window, which draws them as it opens.
func (gui *GUIUI) queue_draw_jobs() {
	if !gui.has_window.Load() || gui.jobs_queued.Swap(true) {
		return
	}
	tk.Async(func() {
		gui.jobs_queued.Store(false)
		gui.draw_jobs()
	})
}

// returns `true` when the running jobs are shown as they are.
func (gui *GUIUI) jobs_caught_up() bool {
	return !gui.has_window.Load() || gui.jobs_drawn.Load() >= gui.App().JobsVersion()
}

// returns the results with a progress bar in this tab, and how full each is. a negative number is
// a bar that moves without filling.
// must be called on the Tk thread.
func (tab *GUITab) Progress() map[string]int {
	percent := map[string]int{}
	for _, id := range slices.Collect(maps.Keys(tab.gui.item_jobs)) {
		if tab.bars.Contains(id) {
			percent[id] = tab.gui.item_jobs[id].Percent()
		}
	}
	return percent
}
