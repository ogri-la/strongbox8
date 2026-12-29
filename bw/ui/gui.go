// the Tcl/Tk user interface for boardwalk.
// a `GUIUI` observes an app's state and renders its results as rows in a table, one tab
// per view.
// widget calls must happen on the Tk thread: use `GUIUI.TkSync` from anywhere else.
package ui

// todo: capture the collapsed/expanded state of rows as gui state, as is already done for
// the selection state.

import (
	"bw/core"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/visualfc/atk/tk"

	mapset "github.com/deckarep/golang-set/v3"
	clone "github.com/huandu/go-clone/generic"
)

// the scripts the application loads at runtime, and tablelist's copyright notice.
// development tools, tests, and tablelist's demos and documentation are not embedded.
//
//go:embed tcl-tk/tablelist7.6/*.tcl tcl-tk/tablelist7.6/scripts tcl-tk/tablelist7.6/COPYRIGHT.txt
//go:embed tcl-tk/tablelist-patches tcl-tk/bw-widgets tcl-tk/ttk-themes
var TCLTK_FS embed.FS

// ---

// called for each row when the user types in the search box.
// `input` is the raw user input.
// `row` maps column title to cell value, including hidden columns.
// return `true` to show the row, `false` to hide it.
type SearchFilter func(input string, row map[string]string) bool

const (
	key_gui_state          = "bw.ui.gui"
	key_details_pane_state = "bw.gui.details-pane"
	key_selected_results   = "bw.gui.selected-rows"
)

var NS_KEYVAL = core.MakeNS("bw", "ui", "keyval")
var NS_VIEW = core.MakeNS("bw", "ui", "view")

// ---

// a row to be inserted into a Tablelist
// note: gui.Row is specific to the gui for now and not general purpose
type Row struct {
	Row      map[string]string `json:"row"`
	Sort     map[string]string `json:"-"` // column title => the text to sort the cell by, see `core.SortableItem`
	Children []Row             `json:"children"`
}

// ---

type Window struct {
	*tk.Window
	theme_editor_frame *tk.Frame
	tabber             *tk.Notebook
	status_bar         *tk.Label // the running jobs, or what providers say
	newer_version      *tk.Label // "version 8.1.0 is available". opens its web page when clicked
	log_count          *tk.Label // "2 warnings". opens the log when clicked
}

// returns the status bar text for the running `job_list`: each job's name and progress, "checking for
// updates (4/10)". a job about one result is shown on its row instead. when there are none it is what
// providers say, `status_list`, or "idle".
func status_text(job_list []core.JobInfo, status_list []core.StatusText) string {
	job_list = slices.DeleteFunc(slices.Clone(job_list), func(job core.JobInfo) bool { return job.ItemID != "" })
	bits := []string{}
	if len(job_list) == 0 {
		for _, status := range status_list {
			bits = append(bits, status.Text)
		}
		if len(bits) == 0 {
			return "idle"
		}
	}
	for _, job := range job_list {
		switch {
		case job.Total > 0:
			bits = append(bits, fmt.Sprintf("%s (%d/%d)", job.Name, job.Done, job.Total))
		case job.Done > 0:
			bits = append(bits, fmt.Sprintf("%s (%d)", job.Name, job.Done))
		default:
			bits = append(bits, job.Name)
		}
	}
	return strings.Join(bits, " · ")
}

// returns the status bar's current text.
func (gui *GUIUI) StatusText() string {
	text := ""
	gui.TkSync(func() {
		text = gui.mw.status_bar.Text()
	})
	return text
}

// --- tablelist

type GUITablelist struct {
	tk.TablelistEx
	OnExpandFnList   []func(full_key string)
	OnCollapseFnList []func(full_key string)
}

// returns a tablelist with sorting, multi-column sorting, extended selection and
// draggable columns enabled.
// panics if the widget cannot be created.
func new_gui_tablelist(parent tk.Widget) *GUITablelist {
	tl, err := tk.NewTablelistEx(parent)
	if err != nil {
		panic("failed to create tablelist")
	}
	widj := &GUITablelist{
		TablelistEx:      *tl,
		OnExpandFnList:   []func(full_key string){},
		OnCollapseFnList: []func(full_key string){},
	}
	widj.LabelCommandSortByColumn()                       // column sort
	widj.LabelCommand2AddToSortColumns()                  // multi-column-sort
	widj.SetSelectMode(tk.TABLELIST_SELECT_MODE_EXTENDED) // click+drag to select
	widj.MovableColumns(true)                             // draggable columns

	// a table otherwise loses its selection, without an event, when another widget gets one.
	// `SetNativeAttribute` ignores this option.
	// unsafe: the script holds a widget id.
	if err := tk.MainInterp().UnsafeEval(widj.Tablelist.Id() + " configure -exportselection 0"); err != nil {
		slog.Error("failed to keep the table's selection to itself", "error", err)
	}

	// unsafe: the script holds a widget id.
	if err := tk.MainInterp().UnsafeEval("::bw::theme::style_table " + widj.Tablelist.Id()); err != nil {
		slog.Error("failed to style a table", "error", err)
	}

	// one callback dispatching to many allows individual callbacks to be toggled,
	// which matters because 'CollapseAll' fires once per row that has children.
	// the expand/collapse virtual events are generated on the tablelist widget itself,
	// not its body, so they are bound here directly: `Tablelist.OnItemExpanded` binds
	// to the body tag and never sees them.
	tk.BindEvent(widj.Tablelist.Id(), "<<TablelistRowExpand>>", func(e *tk.Event) {
		full_key := widj.GetFullKeys2(e.UserData)
		slog.Debug("item expanded", "full-key", full_key)
		for _, fn := range widj.OnExpandFnList {
			fn(full_key)
		}
	})

	tk.BindEvent(widj.Tablelist.Id(), "<<TablelistRowCollapse>>", func(e *tk.Event) {
		full_key := widj.GetFullKeys2(e.UserData)
		slog.Debug("item collapsed", "full-key", full_key)
		for _, fn := range widj.OnCollapseFnList {
			fn(full_key)
		}
	})

	return widj
}

// --- tab

type GUITab struct {
	gui          *GUIUI         // reverse reference to the gui this tab belongs to. from here we can also get the app: tab.gui.app
	tab_body     *tk.PackLayout // every thing inside a tab
	paned        *tk.TKPaned    // first thing within a tab. encloses and splits the tablelist and details widj
	table_widj   *GUITablelist  // tablelist widj, left pane
	details_widj *DetailsWidj   // sidepanel, right pane, hidden by default
	GUIForm      *GUIForm       // the currently open form, if any

	properties      *properties_view // Properties, when it is what the sidepanel shows
	properties_open bool             // Properties is open, though a form may be in front of it
	properties_id   string           // the result Properties is for. empty when no single row is selected

	// paths of the values expanded in Properties, see `raw_path`. kept from one item to the next
	properties_expanded mapset.Set[string]

	title                string                       // name of tab
	filter               func(core.Result) bool       // results in table are filtered by this
	column_list          []UIColumn                   // available columns and their properties for this tab
	declared_titles      mapset.Set[string]           // titles of the columns the tab has declared, see `SetColumnAttrs`
	ItemFkeyIndex        map[string]string            // a mapping of app item IDs => tablelist 'full key'
	FkeyItemIndex        map[string]string            // a mapping of tablelist 'full key' => app item IDs
	IgnoreMissingParents bool                         // results with a parent that are missing get a parent_id of '-1' (top-level)
	expanded_rows        mapset.Set[string]           // 'open' rows
	placeholder_rows     map[string]string            // result ID => full key of its placeholder child row
	search_fn            SearchFilter                 // if set, the search box on this tab uses this fn to decide which rows to show
	search_bar           *tk.PackLayout               // holds the search box
	search_entry         *tk.Entry                    // search box widget, kept so `SetSearchFilter` can enable it
	row_cells            map[string]map[string]string // full key => the cells of the row, column title => value. what the search fn sees
	hidden_rows          mapset.Set[string]           // full keys of the rows the search has hidden
	sortable_titles      mapset.Set[string]           // titles of the columns whose cells may hold a sort value, see `cell_value`
	search_generation    uint64                       // bumped per search, so a search overtaken by a newer one is dropped

	offered      []string          // titles of the columns the tab declared, in the order declared
	preset_list  []ColumnPreset    // offered in the column menu
	on_layout    func(TableLayout) // told of the user's changes. nil when the columns are not the user's to choose
	known_layout TableLayout       // the layout last given or told
	row_batch    map[string]int    // full key => the number of the batch it was inserted in, see `insertion_order`
	batch_count  int               // batches inserted
	needs_sort   bool              // the table is sorted and a row was added or changed since
	sort_queued  bool              // the table is to be sorted again and has not been yet
	sort_after   time.Time         // when the table can next be sorted again

	button_list         []*service_button // beside the search box, see `AddTabParts`
	empty_message       *tk.Label         // shown over the table while it has no rows
	empty_message_shown bool
	bold_rows           mapset.Set[string] // full keys of the rows in bold
	styled_rows         mapset.Set[string] // full keys of the rows with a colour of their own

	status_fn    func(core.Result) ([]core.StatusMark, bool) // see `SetStatus`
	row_statuses map[string]row_status                       // result ID => what `status_fn` said
	bars         mapset.Set[string]                          // IDs of the results with a progress bar

	filter_list      []*tab_filter // see `AddTabParts`
	clear_button     *tk.Button    // nil when the tab has no filters
	changed_rows     []string      // full keys of the rows added or changed since the last search
	searching        bool          // a search is running off the Tk thread
	no_match_message string        // shown over the table while no row matches
	no_rows_message  string        // shown over the table while it has no rows
}

// returns true when the row for `result_id` currently has a placeholder child row.
// must be called on the Tk thread.
func (tab *GUITab) HasPlaceholderRow(result_id string) bool {
	_, present := tab.placeholder_rows[result_id]
	return present
}

// returns `true` when the row for `result_id` is expanded, showing its children.
// must be called on the Tk thread.
func (tab *GUITab) RowExpanded(result_id string) bool {
	fkey, present := tab.ItemFkeyIndex[result_id]
	return present && tab.table_widj.IsExpanded(fkey)
}

// returns the number of child rows, placeholders included, of the row for `result_id`.
// returns -1 when the result has no row in this tab.
// must be called on the Tk thread.
func (tab *GUITab) RowChildCount(result_id string) int {
	fkey, present := tab.ItemFkeyIndex[result_id]
	if !present {
		return -1
	}
	return tab.table_widj.ChildCount(fkey)
}

// returns the value of the Tablelist row option `option`, such as "-hide" or
// "-background", for the row of the result `result_id`.
// returns "" when the result has no row in this tab.
// must be called on the Tk thread.
func (tab *GUITab) RowOption(result_id string, option string) string {
	fkey, present := tab.ItemFkeyIndex[result_id]
	if !present {
		return ""
	}
	out, err := tab.table_widj.Tablelist.RowCGet(fkey, option)
	if err != nil {
		slog.Error("failed to read row option", "id", result_id, "option", option, "error", err)
		return ""
	}
	return out
}

// returns the text in the column titled `column` of the row of the result `result_id`.
// returns "" when the result has no row in this tab or there is no such column.
// a sort value is not included.
// must be called on the Tk thread.
func (tab *GUITab) RowCell(result_id string, column string) string {
	fkey, present := tab.ItemFkeyIndex[result_id]
	if !present {
		return ""
	}
	for i, col := range tab.column_list {
		if col.Title == column {
			out, err := tab.table_widj.Tablelist.CellCGet(fkey+","+core.IntToString(i), "-text")
			if err != nil {
				slog.Error("failed to read cell", "id", result_id, "column", column, "error", err)
				return ""
			}
			if tab.sortable_titles.Contains(column) {
				return cell_text(out)
			}
			return out
		}
	}
	return ""
}

// sorts the rows of this tab by the column titled `title`, lowest first.
// must be called on the Tk thread.
func (tab *GUITab) SortByColumn(title string) error {
	tree := tab.table_widj.Tablelist
	// unsafe: the script holds a widget id and a column number.
	err := tk.MainInterp().UnsafeEval(fmt.Sprintf("%s sortbycolumn %d -increasing", tree.Id(), slices.Index(known_columns(tree), title)))
	tab.known_layout = tab.layout()
	return err
}

// returns the text shown in the column titled `title` for each top-level row, top to bottom.
// must be called on the Tk thread.
func (tab *GUITab) ColumnText(title string) ([]string, error) {
	tree := tab.table_widj.Tablelist
	key_list, err := tree.ChildKeys("root")
	if err != nil {
		return nil, err
	}
	idx := slices.Index(known_columns(tree), title)
	text_list := []string{}
	for _, key := range key_list {
		// unsafe: the script holds a widget id, a row key made by tablelist and a column number.
		text, err := tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf("lindex [%[1]s getformattedcells %[2]s,%[3]d %[2]s,%[3]d] 0", tree.Id(), key, idx))
		if err != nil {
			return nil, err
		}
		text_list = append(text_list, text)
	}
	return text_list, nil
}

// returns the list of known columns.
// must be called within a TkSync block.
func known_columns(tree *tk.Tablelist) []string {
	return tree.ColumnNames(tree.ColumnCount())
}

// adds each column in `new_col_list` to the tablelist `tree`, skipping those that already
// exist.
// an existing column's attributes are not updated.
// returns the titles of the columns added.
// must be called on the Tk thread.
func set_tablelist_cols(new_col_list []UIColumn, tree *tk.Tablelist) mapset.Set[string] {
	kc := known_columns(tree)
	known_cols := map[string]bool{}
	for _, title := range kc {
		known_cols[title] = true
	}

	tk_col_list := []*tk.TablelistColumn{}
	for _, col := range new_col_list {
		_, present := known_cols[col.Title]
		if present {
			slog.Debug("column exists, skipping", "col", col.Title)
			continue
		}

		slog.Debug("column not found, creating", "col", col.Title)

		tk_col_list = append(tk_col_list, tablelist_column(col))
		known_cols[col.Title] = true
	}

	created := mapset.NewSet[string]()
	if len(tk_col_list) > 0 {
		tree.InsertColumnsEx(len(kc), tk_col_list)
		for _, tk_col := range tk_col_list {
			created.Add(tk_col.Title)
		}
	}
	return created
}

// returns the index of the column titled `title` in the tab's table, or -1 when there is
// no such column.
// must be called on the Tk thread.
func (tab *GUITab) column_index(title string) int {
	return slices.Index(known_columns(tab.table_widj.Tablelist), title)
}

// returns the value of the Tablelist column option `option`, such as "-hide" or
// "-width", of the column titled `title`.
// returns "" when the tab has no such column.
// must be called on the Tk thread.
func (tab *GUITab) ColumnOption(title string, option string) string {
	idx := tab.column_index(title)
	if idx < 0 {
		return ""
	}
	out, err := tab.table_widj.Tablelist.ColumnCGet(core.IntToString(idx), option)
	if err != nil {
		slog.Error("failed to read column option", "column", title, "option", option, "error", err)
		return ""
	}
	return out
}

// returns the width in pixels of the column titled `title`, stretching and margins
// included, as its header label shows it.
// returns 0 when the tab has no such column or the column is hidden.
// must be called on the Tk thread.
func (tab *GUITab) ColumnWidth(title string) int {
	idx := tab.column_index(title)
	if idx < 0 {
		return 0
	}
	script := "if {[%[1]v columncget %[2]v -hide]} {list 0} else {%[1]v columnwidth %[2]v -total}"
	// unsafe: the script holds only a widget id and a number.
	width, err := tk.MainInterp().UnsafeEvalAsInt(fmt.Sprintf(script, tab.table_widj.Tablelist.Id(), idx))
	if err != nil {
		slog.Error("failed to read column width", "column", title, "error", err)
		return 0
	}
	return width
}

// returns the width in pixels of the blank space to the right of the last visible column
// of the tab's table. a negative width is how much wider the columns are than the table.
// must be called on the Tk thread.
func (tab *GUITab) BlankWidth() int {
	// the header holds the column labels and is as wide as the space the columns share
	script := `
		set w %v
		set blank [winfo width [set ::tablelist::ns${w}::data(hdr)]]
		for {set c 0} {$c < [$w columncount]} {incr c} {
			if {![$w columncget $c -hide]} {
				incr blank -[$w columnwidth $c -total]
			}
		}
		set blank`
	// unsafe: the script holds only a widget id.
	blank, err := tk.MainInterp().UnsafeEvalAsInt(fmt.Sprintf(script, tab.table_widj.Tablelist.Id()))
	if err != nil {
		slog.Error("failed to read the table's blank width", "error", err)
		return 0
	}
	return blank
}

func (tab *GUITab) OpenDetails() {
	tab.paned.HidePane(1, false)
}

func (tab *GUITab) CloseDetails() {
	tab.paned.HidePane(1, true)
}

// expands the row at `index`, revealing its immediate children only.
// a failure to expand is logged and swallowed.
// must be called on the Tk thread, see `ExpandRow`.
func (tab *GUITab) expand_row(index string) {
	err := tab.table_widj.ExpandPartly1(index)
	if err != nil {
		slog.Error("failed to expand row", "index", index, "error", err)
		// swallow error
	} else {
		slog.Debug("expanded row", "i", index)
	}
}

func (tab *GUITab) ExpandRow(index string) {
	tab.gui.TkSync(func() {
		tab.expand_row(index)
	})
}

// collapses the row at `index` and its descendants.
func (tab *GUITab) CollapseRow(index string) {
	tab.gui.TkSync(func() {
		tab.table_widj.CollapseFully1(index)
	})
}

// sets the background of every row in `index_list` to `colour`.
// a failure to highlight an individual row is logged and the rest still change.
// must be called on the Tk thread, see `GUITab.HighlightManyRows`.
func highlight_row(tab *GUITab, index_list []string, colour string) {
	for _, index := range index_list {
		err := tab.table_widj.RowConfigure(index, map[string]string{"background": colour})
		if err != nil {
			slog.Error("highlighting row", "row", index, "colour", colour, "error", err)
		}
	}
}

// the name of the font of rows tagged `core.TAG_CURRENT`: a table's font, in bold.
const GUI_FONT_BOLD = "BWBoldFont"

// returns the tablelist row options for a result with the given `tags`.
// the colours are always set, an empty value restoring the default, so a tag being removed also
// removes its colour. the font is only set for a row in bold.
// busy wins over muted: what is happening now matters more than how a row is treated.
func row_style(tags mapset.Set[core.Tag], theme Theme) map[string]string {
	style := map[string]string{"background": "", "foreground": ""}
	if tags == nil {
		return style
	}
	if tags.Contains(core.TAG_HAS_UPDATE) {
		style["background"] = theme.colours[colour_row_updated]
	}
	if tags.Contains(core.TAG_MUTED) {
		style["foreground"] = theme.colours[colour_row_muted]
	}
	if tags.Contains(core.TAG_WARNING) {
		style["foreground"] = theme.colours[colour_row_warning]
	}
	if tags.Contains(core.TAG_ERROR) {
		style["foreground"] = theme.colours[colour_row_error]
	}
	if tags.Contains(core.TAG_BUSY) {
		style["foreground"] = theme.colours[colour_row_busy]
	}
	if tags.Contains(core.TAG_CURRENT) {
		style["font"] = GUI_FONT_BOLD
	}
	return style
}

// styles the row `full_key` from the tags of `result`.
// must be called on the Tk thread.
func style_row(tab *GUITab, full_key string, result core.Result) {
	style := row_style(result.Tags, tab.gui.theme)
	// a font is slow to set, so it is only cleared from a row that has one
	if style["font"] != "" {
		tab.bold_rows.Add(full_key)
	} else if tab.bold_rows.Contains(full_key) {
		tab.bold_rows.Remove(full_key)
		style["font"] = ""
	}
	if style["background"] != "" || style["foreground"] != "" {
		tab.styled_rows.Add(full_key)
	} else {
		tab.styled_rows.Remove(full_key)
	}
	err := tab.table_widj.RowConfigure(full_key, style)
	if err != nil {
		tab.draw_error("failed to style row", "row", full_key, "error", err)
	}
}

func (tab *GUITab) HighlightManyRows(index_list []string, colour string) {
	tab.gui.TkSync(func() {
		highlight_row(tab, index_list, colour)
	})
}

func (tab *GUITab) HighlightRow(index string, colour string) {
	tab.HighlightManyRows([]string{index}, colour)
}

// installs `fn` as this tab's search callback and enables its search box.
// a nil `fn` disables the search box, which is the state a tab starts in.
func (tab *GUITab) SetSearchFilter(fn SearchFilter) {
	tab.gui.TkSync(func() {
		tab.search_fn = fn
		tab.search_generation++ // a search in flight is overtaken
		if tab.search_entry != nil {
			if fn == nil {
				tab.search_entry.SetState(tk.StateDisable)
			} else {
				tab.search_entry.SetState(tk.StateNormal)
			}
		}
	})
}

// returns the full keys of the rows in `cells` that `fn` rejects for `text`: the rows a
// search for `text` hides. pure.
func rows_to_hide(cells map[string]map[string]string, fn SearchFilter, text string) mapset.Set[string] {
	hide := mapset.NewSet[string]()
	for key, row := range cells {
		if !fn(text, row) {
			hide.Add(key)
		}
	}
	return hide
}

// returns the rows to hide and the rows to show to go from the rows in `hidden` to the
// rows in `wanted`, each sorted. pure.
func hide_delta(hidden mapset.Set[string], wanted mapset.Set[string]) (to_hide []string, to_show []string) {
	to_hide = wanted.Difference(hidden).ToSlice()
	to_show = hidden.Difference(wanted).ToSlice()
	sort.Strings(to_hide)
	sort.Strings(to_show)
	return to_hide, to_show
}

// hides and shows the rows with the given full keys in one tablelist call, see
// `set_hidden` in `tablelist-patches/patches.tcl`. nothing to do is not an error.
// must be called on the Tk thread.
func set_hidden(tab *GUITab, to_hide []string, to_show []string) error {
	if len(to_hide) == 0 && len(to_show) == 0 {
		return nil
	}
	script := fmt.Sprintf("::bw::tablelist::set_hidden %s %s %s", tab.table_widj.Tablelist.Id(), tk.QuoteList(to_hide), tk.QuoteList(to_show))
	// unsafe: the script holds a widget id and quoted row keys.
	return tk.MainInterp().UnsafeEval(script)
}

// hides and shows the given result rows for a search, and records them as hidden or not.
// a row no longer in the table is skipped.
// must be called on the Tk thread.
func apply_hidden(tab *GUITab, to_hide []string, to_show []string) {
	present := func(key_list []string) []string {
		kept := []string{}
		for _, key := range key_list {
			if _, ok := tab.row_cells[key]; ok {
				kept = append(kept, key)
			}
		}
		return kept
	}
	to_hide, to_show = present(to_hide), present(to_show)
	if err := set_hidden(tab, to_hide, to_show); err != nil {
		tab.draw_error("failed to hide rows", "error", err)
		return
	}
	tab.hidden_rows.Append(to_hide...)
	tab.hidden_rows.RemoveAll(to_show...)
	tab.gui.queue_update_buttons() // a hidden row is not acted on
}

// shows the rows matched by this tab's filters, and its search fn for `text`, and hides the rest, now.
// only rows whose hidden state changes are touched.
// does nothing when the tab has neither.
// must be called on the Tk thread. `Search` does the same without blocking it.
func (tab *GUITab) ApplySearchFilter(text string) {
	fn := tab.row_filter()
	if fn == nil {
		return
	}
	tab.search_generation++ // a search in flight is overtaken
	tab.searching = false
	tab.changed_rows = nil
	to_hide, to_show := hide_delta(tab.hidden_rows, rows_to_hide(tab.row_cells, fn, text))
	apply_hidden(tab, to_hide, to_show)
	tab.draw_clear()
	tab.draw_empty_message()
}

// shows the rows matched by this tab's filters, and its search fn for `text`, and hides the rest.
// the search runs off the Tk thread over a snapshot of the rows, so typing stays
// responsive; only the rows whose hidden state changes come back to the Tk thread, in
// one call. a search overtaken by a newer one is dropped.
// must be called on the Tk thread.
func (tab *GUITab) Search(text string) {
	fn := tab.row_filter()
	if fn == nil {
		return
	}
	tab.searching = true
	tab.changed_rows = nil
	tab.draw_clear()
	tab.search_generation++
	generation := tab.search_generation
	// the inner maps are never changed once made, so the outer map is all to copy
	snapshot := maps.Clone(tab.row_cells)
	go func() {
		wanted := rows_to_hide(snapshot, fn, text)
		tk.Async(func() {
			if generation != tab.search_generation {
				return
			}
			tab.searching = false
			to_hide, to_show := hide_delta(tab.hidden_rows, wanted)
			apply_hidden(tab, to_hide, to_show)
			tab.draw_empty_message()
		})
	}()
}

func (tab *GUITab) SetTitle(title string) {
	tab.gui.TkSync(func() {
		tab.title = title
		tab.gui.mw.tabber.SetTab(tab.tab_body, title)
	})
}

// hides or shows the column at `idx` of `tree`, when it is not already so.
// must be called on the Tk thread.
func set_column_hidden(tree *tk.Tablelist, idx int, hide bool) {
	current, err := tree.ColumnCGet(core.IntToString(idx), "-hide")
	if err != nil {
		slog.Error("failed to read whether a column is hidden", "column", idx, "error", err)
		return
	}
	if (current == "1") == hide {
		return
	}
	if err := tree.ColumnConfigure(core.IntToString(idx), tk.WidgetAttr{Key: "hide", Value: strconv.FormatBool(hide)}); err != nil {
		slog.Error("failed to hide or show a column", "column", idx, "hide", hide, "error", err)
	}
}

// sets the kind and widths of the existing column at `idx` of `tree` from `col`, see
// `tablelist_column`.
// must be called on the Tk thread.
func set_column_widths(tree *tk.Tablelist, idx int, col UIColumn) {
	tk_col := tablelist_column(col)
	err := tree.ColumnConfigure(core.IntToString(idx),
		tk.WidgetAttr{Key: "width", Value: tk_col.Width},
		tk.WidgetAttr{Key: "maxwidth", Value: tk_col.MaxWidth})
	if err != nil {
		slog.Error("failed to set column widths", "column", col.Title, "error", err)
	}
}

// moves the text of each placeholder row of `tab` from the column at `from` to the column
// at `to`, see `insert_placeholder_row`.
// must be called on the Tk thread.
func move_placeholder_text(tab *GUITab, from int, to int) {
	tree := tab.table_widj.Tablelist
	for result_id, fkey := range tab.placeholder_rows {
		err := tree.CellConfigure(fkey+","+core.IntToString(from), map[string]string{"text": ""})
		if err == nil {
			err = tree.CellConfigure(fkey+","+core.IntToString(to), map[string]string{"text": "..."})
		}
		if err != nil {
			slog.Error("failed to move placeholder text", "result-id", result_id, "error", err)
		}
	}
}

// sets the order, visibility and stretching of the columns of `tab` from `tab.column_list`.
// the declared columns come first, in declared order. a column that is not declared is
// hidden. the tree's expand controls go in the first visible column.
// every column must already exist in the table.
// must be called on the Tk thread.
func apply_column_layout(tab *GUITab) {
	tree := tab.table_widj.Tablelist

	wanted := column_titles(tab.column_list)
	known := known_columns(tree)
	for _, title := range wanted {
		if !slices.Contains(known, title) {
			slog.Error("declared column is missing from the table", "column", title)
		}
	}
	move_list, order := column_moves(known, wanted)
	for _, move := range move_list {
		if err := tree.MoveColumn(move[0], move[1]); err != nil {
			slog.Error("failed to move column", "from", move[0], "to", move[1], "error", err)
		}
	}

	hide_list := column_hide_states(order, tab.column_list)
	for idx, hide := range hide_list {
		set_column_hidden(tree, idx, hide)
	}

	stretch_idx_list := []string{}
	for _, idx := range stretch_indices(order, tab.column_list) {
		stretch_idx_list = append(stretch_idx_list, core.IntToString(idx))
	}
	if err := tree.SetNativeAttribute("stretch", strings.Join(stretch_idx_list, " ")); err != nil {
		slog.Error("failed to set the stretch columns", "columns", stretch_idx_list, "error", err)
	}

	tree_col := first_visible_index(hide_list)
	old_tree_col, err := tree.TreeColumnIndex()
	if err != nil {
		slog.Error("failed to read the tree column", "error", err)
	} else if old_tree_col != tree_col {
		move_placeholder_text(tab, old_tree_col, tree_col)
	}
	if err := tree.TreeColumn(tree_col); err != nil {
		slog.Error("failed to set the tree column", "error", err)
	}
	tab.raise_empty_message()
}

// declares the columns of this tab, replacing whatever was declared before.
// a column not in `column_list`, or marked hidden in it, is hidden.
// the columns are re-ordered to match the order given.
// a column's kind and widths apply when the column is first declared, so widths the user
// chose are kept when the tab declares its columns again. which columns stretch is set on
// each call.
// columns are otherwise created as rows are added to the table.
// panics when `column_list` is invalid, see `ValidateColumns`.
func (tab *GUITab) SetColumnAttrs(column_list []UIColumn) {
	if err := ValidateColumns(column_list); err != nil {
		var title string
		tab.gui.TkSync(func() { title = tab.title })
		slog.Error("invalid column declaration", "tab", title, "error", err)
		panic("programming error")
	}
	tab.gui.TkSync(func() {
		tree := tab.table_widj.Tablelist
		created := set_tablelist_cols(column_list, tree)
		known := known_columns(tree)
		// a column that rows created before it was declared takes its declared widths now
		for _, col := range column_list {
			if !created.Contains(col.Title) && !tab.declared_titles.Contains(col.Title) {
				set_column_widths(tree, slices.Index(known, col.Title), col)
			}
			tab.declared_titles.Add(col.Title)
		}
		tab.column_list = slices.Clone(column_list)
		tab.offered = column_titles(column_list)
		apply_column_layout(tab)
		tab.known_layout = tab.layout()
	})
}

// ---

// returns true when `result` awaits an on-demand load of its children.
func has_unrealised_lazy_children(result core.Result) bool {
	if result.ChildrenRealised || result.Item == nil {
		return false
	}
	item, is_item := result.Item.(core.ItemInfo)
	return is_item && item.ItemHasChildren() == core.ITEM_CHILDREN_LOAD_LAZY
}

// how long a lazy load may take before its placeholder row is shown, see
// `reveal_placeholder_later`.
const PLACEHOLDER_REVEAL_DELAY = 150 * time.Millisecond

// inserts a placeholder child row under `parent_fkey` so a row with unrealised lazy
// children shows an expand affordance before its children exist.
// the placeholder is a bare table row: it never enters application state. it starts
// hidden, so a quick load replaces it with the real children in one visible change,
// see `reveal_placeholder_later`.
// a row that already has a placeholder is a no-op.
// returns true when a placeholder was inserted. the parent row is NOT collapsed here:
// tablelist marks a parent expanded when it gains its first child, and each `collapse`
// call repaints the table, so the caller must collapse the parent, batched where
// possible.
// must be called on the Tk thread.
func insert_placeholder_row(tab *GUITab, result_id string, parent_fkey string) bool {
	if _, present := tab.placeholder_rows[result_id]; present {
		return false
	}

	cells := make([]string, len(tab.column_list))
	if len(cells) == 0 {
		cells = []string{""}
	}
	// the text goes in the column with the expand controls, the first visible one
	tree_col, err := tab.table_widj.Tablelist.TreeColumnIndex()
	if err != nil || tree_col >= len(cells) {
		tree_col = 0
	}
	cells[tree_col] = "..."

	fkey_list := tab.table_widj.InsertChildList(parent_fkey, 0, [][]string{cells})
	if len(fkey_list) != 1 {
		slog.Error("expected one full key inserting placeholder row", "result-id", result_id, "full-keys", fkey_list)
		return false
	}
	tab.placeholder_rows[result_id] = fkey_list[0]
	return true
}

// hides the placeholder rows of `result_id_list` in one call, see `insert_placeholder_row`.
// must be called on the Tk thread.
func hide_placeholder_rows(tab *GUITab, result_id_list []string) {
	fkey_list := []string{}
	for _, result_id := range result_id_list {
		if fkey, present := tab.placeholder_rows[result_id]; present {
			fkey_list = append(fkey_list, fkey)
		}
	}
	if err := set_hidden(tab, fkey_list, nil); err != nil {
		slog.Error("failed to hide placeholder rows", "error", err)
	}
}

// shows the placeholder row of `result_id` once `PLACEHOLDER_REVEAL_DELAY` has passed,
// if the row still has one: a load still running by then deserves a sign of it.
// a placeholder already replaced by real children is left alone.
func reveal_placeholder_later(tab *GUITab, result_id string) {
	time.AfterFunc(PLACEHOLDER_REVEAL_DELAY, func() {
		tk.Async(func() {
			fkey, present := tab.placeholder_rows[result_id]
			if !present {
				return
			}
			if err := set_hidden(tab, nil, []string{fkey}); err != nil {
				slog.Error("failed to show placeholder row", "result-id", result_id, "error", err)
			}
		})
	})
}

// removes the placeholder child row of the result `result_id`, if it has one.
// must be called on the Tk thread.
func remove_placeholder_row(tab *GUITab, result_id string) {
	fkey, present := tab.placeholder_rows[result_id]
	if !present {
		return
	}
	tab.table_widj.Delete2(fkey)
	delete(tab.placeholder_rows, result_id)
}

// returns the items of the 'Edit' menu.
// currently only the theme editor, and only in a development build: theme switching is
// disabled while 'parade' is the sole supported theme.
func build_edit_menu() []core.MenuItem {
	menuitem_list := []core.MenuItem{}

	// disabled. theme switching returns once more than one theme is supported.
	/*
		// bw/ui/tcl-tk/ttk-themes
		theme_list := mapset.NewSet("black", "clearlooks", "parade", "plastik")

		for _, theme := range tk.TtkTheme.ThemeIdList() {
			if theme == "scid" {
				// something wrong with this one
				continue
			}
			if theme_list.Contains(theme) {
				menuitem_list = append(menuitem_list, core.MenuItem{Name: theme, Fn: func(app *core.App) {
					tk.TtkTheme.SetThemeId(theme)
				}})
			}
		}
	*/

	menuitem_list = append(menuitem_list, theme_editor_menu_items()...)

	return menuitem_list
}

// returns the currently selected tab.
// must be called on the Tk thread, see `GetCurrentTab`.
func (gui *GUIUI) current_tab() *GUITab {
	idx := gui.mw.tabber.CurrentTabIndex()
	return gui.TabList[idx]
}

func (gui *GUIUI) GetCurrentTab() *GUITab {
	var tab *GUITab
	gui.TkSync(func() {
		tab = gui.current_tab()
	})
	return tab
}

// returns a menu item per registered service, each opening that service's form.
// the gui is built before the providers start, so this returns nothing until
// `GUIUI.RebuildMenu` is called after they have.
func build_provider_services_menu(gui *GUIUI) []core.MenuItem {
	ret := []core.MenuItem{}
	for _, service := range gui.App().FunctionList() {
		ret = append(ret, core.MenuItem{
			Name: service.Label,
			Fn: func(*core.App) {
				// opening a form waits for the Tk thread, so it leaves it first
				tab := gui.current_tab()
				go tab.OpenForm(service, nil)
			},
		})
	}

	return ret
}

// calls the given `service` with `args`, opening a form on the current tab for any
// further input.
// todo: a form is opened even when the service needs no further input.
func (gui *GUIUI) CallService(service core.Service, args core.ServiceFnArgs) {
	tab := gui.current_tab()
	tab.OpenForm(service, args.ArgList)
	return
}

// returns the About dialog's title and message from the app's keyvals: a provider sets
// 'app.name' and 'app.about', and 'app.update-available' when a newer version exists.
func about_text(state *core.State) (string, string) {
	title := state.GetKeyVal("app.name")
	if title == "" {
		title = state.GetKeyVal("bw.app.name")
	}
	message := strings.ReplaceAll(state.GetKeyVal("app.about"), `\n`, "\n")
	if message == "" {
		message = fmt.Sprintf("version: %s", state.GetKeyVal("bw.app.version"))
	}
	if newer := state.GetKeyVal("app.update-available"); newer != "" {
		message += fmt.Sprintf("\n\nversion %s is available", newer)
		if url := state.GetKeyVal("app.update-url"); url != "" {
			message += "\n" + url
		}
	}
	return title, message
}

// divides a cell's sort value from the text it shows. a control character, so it is
// unlikely to be in either.
const SORT_VALUE_SEPARATOR = "\x1f"

// returns what a table cell showing `text` holds. in a `sortable` column that is the sort
// value, the separator, then the text: tablelist sorts the whole and shows the text, see
// `mark_sortable_columns`. without a `sort_value` the text is sorted.
func cell_value(text string, sort_value string, sortable bool) string {
	if !sortable {
		return text
	}
	if sort_value == "" {
		if !strings.Contains(text, SORT_VALUE_SEPARATOR) {
			return text
		}
		sort_value = text
	}
	return strings.ReplaceAll(sort_value, SORT_VALUE_SEPARATOR, "") + SORT_VALUE_SEPARATOR + text // "0023\x1f23"
}

// returns the text shown by a cell of a sortable column holding `value`, see `cell_value`.
func cell_text(value string) string {
	if _, text, found := strings.Cut(value, SORT_VALUE_SEPARATOR); found {
		return text
	}
	return value
}

// returns what the cells of `row` hold, one per column in `col_list`.
func row_values(row Row, col_list []UIColumn, sortable mapset.Set[string]) []string {
	value_list := []string{}
	for _, col := range col_list {
		value_list = append(value_list, cell_value(row.Row[col.Title], row.Sort[col.Title], sortable.Contains(col.Title)))
	}
	return value_list
}

// prepares the columns that `row_list` has sort values for, so their cells show their text
// alone. only these columns are changed, as tablelist then formats each of their cells.
// must be called on the Tk thread, before the rows are put in the table.
func mark_sortable_columns(tab *GUITab, row_list []Row) {
	title_set := mapset.NewSet[string]()
	for _, row := range row_list {
		for title := range row.Sort {
			title_set.Add(title)
		}
	}
	tree := tab.table_widj.Tablelist
	for _, title := range title_set.Difference(tab.sortable_titles).ToSlice() {
		idx := core.IntToString(slices.Index(known_columns(tree), title))
		if err := tree.ColumnConfigure(idx, tk.WidgetAttr{Key: "formatcommand", Value: "::bw::tablelist::cell_text"}); err != nil {
			tab.draw_error("failed to prepare column for sorting", "column", title, "error", err)
			continue
		}
		tab.sortable_titles.Add(title)
		// rows already in the table hold their text alone
		for fkey, cells := range tab.row_cells {
			text := cells[title]
			value := cell_value(text, "", true)
			if value == text {
				continue
			}
			if err := tree.CellConfigure(fkey+","+idx, map[string]string{"text": value}); err != nil {
				tab.draw_error("failed to prepare cell for sorting", "column", title, "error", err)
			}
		}
	}
}

// inserts `row_list` into `tree` and returns the number of rows inserted.
// `item_idx` and `fkey_idx` are updated in place with the mapping between result IDs and
// the tablelist keys of the new rows.
// panics if `row_list` is empty or `parent` is an empty string.
//
// Parameters:
//   - parent: the parent to insert under. "-1" means the invisible root, so the rows
//     appear top-level. any other value is the index of the parent row.
//   - sortable: titles of the columns whose cells may hold a sort value.
//   - cidx: where among the parent's children to insert. 0 inserts at the beginning, and
//     a value equal to the parent's child count inserts at the end.
//
// - https://www.nemethi.de/tablelist/tablelistWidget.html#insertchildlist
func _insert_treeview_items(tree *tk.Tablelist, parent string, cidx int, row_list []Row, col_list []UIColumn, sortable mapset.Set[string], item_idx map[string]string, fkey_idx map[string]string) int {

	if len(row_list) == 0 {
		panic("row list is empty")
	}

	if parent == "" {
		panic("parent_id is empty")
	}

	var parent_idx string
	if parent == "-1" {
		parent_idx = "root"
	} else {
		parent_idx = parent
	}

	parent_list := [][]string{}
	for _, row := range row_list {
		parent_list = append(parent_list, row_values(row, col_list, sortable))
	}

	// insert the parents

	slog.Debug("inserting rows", "num", len(parent_list), "parent", parent, "parent-fk", parent_idx)

	full_key_list := tree.InsertChildList(parent_idx, cidx, parent_list)
	slog.Debug("results of inserting children", "fkl", full_key_list)

	for idx, row_full_key := range full_key_list {
		row_id := row_list[idx].Row["id"]
		item_idx[row_id] = row_full_key
		fkey_idx[row_full_key] = row_id
		slog.Debug("adding full key to index", "key", row_id, "val", row_full_key, "val2", row_list[idx])
	}

	return len(row_list)
}

// returns the rows and columns for the given `result_list`.
// does not consider children, does not recurse.
// a non-empty `col_list` fixes the columns: values outside it are dropped and no new
// columns are added. an empty one grows the column list to cover every field found.
// results with no item are skipped, as are results whose item is not a `core.ItemInfo`.
func build_treeview_row(result_list []core.Result, col_list []UIColumn) ([]Row, []UIColumn) {
	fixed := len(col_list) > 0

	if !fixed {
		col_list = []UIColumn{
			{Title: "id"},
			{Title: "ns"},
		}
	}

	col_idx := mapset.NewSet[string]()
	for _, col := range col_list {
		col_idx.Add(col.Title)
	}

	row_list := []Row{}
	for _, result := range result_list {
		if result.Item == nil { // dummy row/unrealised row, skip
			continue
		}

		row := Row{Row: map[string]string{
			"id": result.ID,
			"ns": result.NS.String(),
		}}

		if core.HasItemInfo(result.Item) {
			item := result.Item.(core.ItemInfo)

			if !fixed {
				for _, col := range item.ItemKeys() {
					if !col_idx.Contains(col) {
						col_list = append(col_list, UIColumn{Title: col})
						col_idx.Add(col)
					}
				}
			}

			for col, val := range item.ItemMap() {
				if col_idx.Contains(col) {
					row.Row[col] = val
					//if val == core.ITEM_LOOKUP_VALUE {
					//	row.Row[col] = item.ItemValueLookup(col, gui)
					//}
				}
			}

			if sortable, ok := result.Item.(core.SortableItem); ok {
				row.Sort = map[string]string{}
				for col, val := range sortable.ItemSortMap() {
					if val != "" && col_idx.Contains(col) {
						row.Sort[col] = val
					}
				}
			}
		}
		row_list = append(row_list, row)
	}

	return row_list, col_list
}

// ---

func details_widj(gui *GUIUI, parent tk.Widget, onclosefn func(), body tk.Widget) *DetailsWidj {
	p := tk.NewPackLayout(parent, tk.SideTop)

	btn := tk.NewButton(parent, "close")
	btn.OnCommand(onclosefn)
	p.AddWidget(btn)

	if body != nil {
		p.AddWidget(body)
	}

	return &DetailsWidj{
		p,
	}
}

type DetailsWidj struct {
	*tk.PackLayout
}

// builds a text entry widget with a "Search:" label.
// The entry is created disabled and enabled once the owning tab has a `SearchFilter` fn set
// via `SetSearchFilter`.
// On keypress, the tab's `SearchFilter` is invoked once per row with the user's input and a `{column-title: cell-value}` map.
// When the fn returns `false` the row is hidden.
func MakeSearchBar(gui *GUIUI, parent tk.Widget) (*tk.PackLayout, *tk.Entry) {
	layout := tk.NewHPackLayout(parent)

	txt := tk.NewLabel(layout, "Search:")
	entry := tk.NewEntry(layout)
	entry.SetState(tk.StateDisable) // enabled by GUITab.SetSearchFilter

	layout.AddWidget(txt)
	layout.AddWidget(entry)

	// global event bind for 'ctrl-f', but only apply to entry widget in current tab
	tk.BindEvent(".", "<Control-f>", func(e *tk.Event) {
		prefix := gui.mw.tabber.CurrentTab().Id()
		if strings.HasPrefix(entry.Id(), prefix) {
			slog.Debug("setting focus", "sb", entry.Id())
			entry.SetFocus()
		}
	})

	var (
		mu             sync.Mutex
		debounce_timer *time.Timer
		delay          = 200 * time.Millisecond
	)

	// widget event bind for keypresses
	entry.BindKeyEvent(func(e *tk.KeyEvent) {

		mu.Lock()
		defer mu.Unlock()

		// cancel previous timer if it exists
		if debounce_timer != nil {
			debounce_timer.Stop()
		}

		// start a new timer. runs only after 300ms of no keypresses
		debounce_timer = time.AfterFunc(delay, func() {
			gui.TkSync(func() {
				ctab := gui.mw.tabber.CurrentTab()

				// during the debounce period it is possible the current tab has changed!
				// check that the text entry still belongs to the current tab.
				// if not, just exit early.
				entry_id := entry.Id() // ".notebook.tabframe3.hpacklayout5.entry7"
				prefix := ctab.Id()    // ".notebook.tabframe3"
				if !strings.HasPrefix(entry_id, prefix) {
					return
				}

				gui.current_tab().Search(entry.Text())
			})
		})
	})

	return layout, entry
}

// returns the menu for the `selected` rows of `tab`: the services offered for them, then what every
// row has.
// must be called on the Tk thread.
func (tab *GUITab) context_menu(selected []core.Result) *tk.Menu {
	gui := tab.gui
	context_menu := tk.NewMenu(tab.table_widj.Tablelist)
	context_menu.SetTearoff(false)

	// each group of selected items of the same type gets a header, followed by the
	// services offered for it. services that do not apply right now are disabled.
	group_list := core.SelectionGroups(gui.App().TypeMap, gui.App(), selected)
	has_services := len(group_list) > 0
	for _, group := range group_list {
		header := tk.NewAction(fmt.Sprintf("%v (%v items)", group.Type, len(group.Items))) // "bw.File (2 items)"
		context_menu.AddActionWithState(header, "disabled")

		for _, ss := range group.ServiceList {
			service := ss.Service
			items := group.Items
			action := tk.NewAction(service.Label)
			action.OnCommand(func() {
				gui.InvokeSelectionService(service, items)
			})
			state := "normal"
			if !ss.Enabled {
				state = "disabled"
			}
			context_menu.AddActionWithState(action, state)
		}
	}

	if has_services {
		context_menu.AddSeparator()
	}

	log_action := tk.NewAction("Show log")
	log_action.OnCommand(func() {
		gui.ShowLog(selected)
	})
	context_menu.AddAction(log_action)

	props_action := tk.NewAction("Properties")
	props_state := "disabled"
	if len(selected) == 1 {
		props_state = "normal"
		props_action.OnCommand(func() { tab.OpenProperties(selected[0].ID) })
	}
	context_menu.AddActionWithState(props_action, props_state)
	return context_menu
}

func AddTab(gui *GUIUI, title string, viewfn core.ViewFilter) {

	/*
	    ___________________
	   |tab body___________|
	   |tab|_|_|_|_|     x||
	   |           |      ||
	   |  results  |detail||
	   |   view    |      ||
	   |___________|______||
	   |___________________|

	*/

	// parents of both of these is gui.mw ...
	tab_body := tk.NewVPackLayout(gui.mw.tabber)

	// ---

	search_bar, search_entry := MakeSearchBar(gui, tab_body)
	tab_body.AddWidgetEx(search_bar, tk.FillX, false, 0) // fill space horizontally (not vertically), do not expand

	// ---

	paned := tk.NewTKPaned(tab_body, tk.Horizontal)

	table_widj := new_gui_tablelist(paned)
	table_id := table_widj.Id()
	gui.widget_ref[table_id] = table_widj

	var tab *GUITab
	d_widj := details_widj(gui, paned, func() { tab.close_details() }, nil)

	paned.AddWidget(table_widj, &tk.WidgetAttr{Key: "minsize", Value: "50p"}, &tk.WidgetAttr{Key: "stretch", Value: "always"})

	paned.AddWidget(d_widj, &tk.WidgetAttr{Key: "minsize", Value: "50p"}, &tk.WidgetAttr{Key: "width", Value: "50p"})
	paned.HidePane(1, true)

	tab_body.AddWidgetEx(paned, tk.FillBoth, true, 0)

	gui.mw.tabber.AddTab(tab_body, title)

	tab = &GUITab{
		gui:              gui,
		tab_body:         tab_body,
		paned:            paned,
		table_widj:       table_widj,
		details_widj:     d_widj,
		search_bar:       search_bar,
		search_entry:     search_entry,
		title:            title,
		filter:           viewfn,
		ItemFkeyIndex:    map[string]string{},
		FkeyItemIndex:    map[string]string{},
		expanded_rows:    mapset.NewSet[string](),
		declared_titles:  mapset.NewSet[string](),
		placeholder_rows: map[string]string{},
		row_cells:        map[string]map[string]string{},
		row_batch:        map[string]int{},
		empty_message:    tk.NewLabel(table_widj.Tablelist, ""), // in the table, which is painted off screen and copied over what is beside it
		bold_rows:        mapset.NewSet[string](),
		styled_rows:      mapset.NewSet[string](),
		row_statuses:     map[string]row_status{},
		bars:             mapset.NewSet[string](),
		sortable_titles:  mapset.NewSet[string](),
		hidden_rows:      mapset.NewSet[string](),

		properties_expanded: mapset.NewSet[string](),
	}
	gui.TabList = append(gui.TabList, tab)
	gui.tab_idx[title] = tab_body.Id()
	gui.offscreen_table(tab)

	// ---

	// expanding a row with unrealised lazy children triggers an on-demand load.
	// the load runs off the Tk thread and the loaded children arrive through the
	// usual state-change notifications.
	table_widj.OnExpandFnList = append(table_widj.OnExpandFnList, func(full_key string) {
		tab.expanded_rows.Add(full_key)
		result_id, present := tab.FkeyItemIndex[full_key]
		if !present {
			// not a result row, e.g. a placeholder
			return
		}
		gui.realise_lazy_children(result_id)
		if tab.HasPlaceholderRow(result_id) {
			reveal_placeholder_later(tab, result_id)
		}
	})

	table_widj.OnCollapseFnList = append(table_widj.OnCollapseFnList, func(full_key string) {
		tab.expanded_rows.Remove(full_key)
	})

	// ---

	// double clicking a tablelist row toggles expand/collapse
	table_widj.BindEvent("<Double-1>", func(e *tk.Event) {
		row_idx := "active"
		if table_widj.ChildCount(row_idx) == 0 {
			return
		}
		fkey := table_widj.GetFullKeys2(row_idx)
		if table_widj.IsExpanded(row_idx) {
			table_widj.CollapseFully1(fkey)
		} else {
			table_widj.ExpandPartly1(fkey)
		}
	})

	// ---

	// generated on the table itself, not its body, see `new_gui_tablelist`
	tk.BindEvent(table_widj.Tablelist.Id(), "<<TablelistSelect>>", func(*tk.Event) {
		tab.follow_selection()
		gui.queue_update_buttons()
	})
	tab.bind_headings()
	tab.bind_cells()

	// right clicking a tablelist row.
	err := table_widj.BindEvent("<ButtonRelease-3>", func(e *tk.Event) {

		widj := table_widj

		// `ActivateAtGlobal` moves the "active" cursor to the row under the right-click
		// using _global_ (screen) coordinates since the event fires on the tablelist mega-widget.
		widj.ActivateAtGlobal(e.GlobalPosX, e.GlobalPosY)

		// check if newly clicked row is part of the current selection.
		// if so, nothing happens and selected rows are preserved.
		// some subtle behaviour here: you must right-click _within_ the multiple selected rows to preserve them.
		// you can't select multiple rows then right-click a row that isn't selected. that deselects them.
		if !widj.SelectionIncludes("active") {
			// current row not selected, clears all selected from start (0) to end
			widj.SelectionClearRange("0", "end")
			// then select just the right-clicked row
			widj.SelectionSet("active")
		}

		id_list := widj.CurSelection3()

		// for each row index, find the full key, find the result in state, add it to a list
		res_list := []*core.Result{}
		for _, id := range id_list {
			idstr := core.IntToString(id)
			fkey := widj.GetFullKeys2(idstr)

			if result := gui.row_result(tab.FkeyItemIndex[fkey]); result != nil {
				res_list = append(res_list, result)
			}
		}

		selected := make([]core.Result, len(res_list))
		for i, r := range res_list {
			selected[i] = *r
		}

		gui.PopupMenu(tab.context_menu(selected), e.GlobalPosX, e.GlobalPosY)
	})
	if err != nil {
		panic(fmt.Sprintf("error! %v", err))
	}

}

// returns `result_list` sorted so that every parent comes before its children, which is
// the order the table requires for insertion.
// results whose parent is not in `result_list` are treated as top-level and come first.
// a result is returned at most once, so a cycle cannot loop forever.
// results unreachable from any root are dropped.
func sort_insertion_order(result_list []core.Result) []core.Result {
	all_idx := mapset.NewSet[string]()
	child_idx := map[string][]core.Result{} // {parent.ID => [child, child, ...], ...}
	for _, r := range result_list {
		child_idx[r.ParentID] = append(child_idx[r.ParentID], r)
		all_idx.Add(r.ID)
	}

	// parents not found in `result_list`. their children come first
	roots := []string{}
	for _, r := range result_list {
		if !all_idx.Contains(r.ParentID) {
			roots = append(roots, r.ParentID)
		}
	}

	queue := roots
	new_results_ordered := []core.Result{}
	visited := mapset.NewSet[string]() // prevent cycles/duplicates. only an issue if duplicate children exist

	for len(queue) > 0 {
		parentID := queue[0]
		queue = queue[1:]
		for _, child := range child_idx[parentID] {
			if !visited.Contains(child.ID) {
				new_results_ordered = append(new_results_ordered, child)
				queue = append(queue, child.ID)
				visited.Add(child.ID)
			}
		}
	}

	return new_results_ordered
}

// adds the results named in `id_list`, read from `snapshot`, to the given `tab`'s table.
// a result failing the tab's view filter is not shown, and neither are its children
// unless the tab ignores missing parents, in which case they become top-level.
// rows are inserted in batches grouped by parent, because a batch may need the table key
// of a row inserted by the previous batch.
// must be called on the Tk thread, see `AddRowToTree`.
// panics if an ID in `id_list` is not in `snapshot`.
func add_row_to_tree(gui *GUIUI, tab *GUITab, snapshot map[string]core.Result, id_list ...string) {
	tree := tab.table_widj

	excluded := map[string]bool{}

	result_list := []core.Result{}
	for _, id := range id_list {
		result, present := snapshot[id]
		if !present {
			slog.Error("GUI, result with id not found in snapshot", "id", id)
			panic("programming error")
		}

		if !tab.filter(result) {
			slog.Debug("row excluded and won't be present in tab", "tab", tab.title, "id", id, "result-ns", result.NS)
			excluded[result.ID] = true
			continue
		}

		result_list = append(result_list, result)
	}

	if len(result_list) == 0 {
		return
	}

	// todo: ignoring missing parents doubles as shorthand for 'no grouping'. separate the two.
	if !tab.IgnoreMissingParents {
		result_list = sort_insertion_order(result_list)
	}

	no_parent := "-1"
	bunch_list := core.Bunch(result_list, func(r core.Result) any {
		return r.ParentID
	})

	rows_inserted := 0
	placeholder_parents := mapset.NewSet[string]() // full keys of rows that gained a placeholder
	placeholder_owners := []string{}               // result IDs of those rows

	// figure out which parent to insert each bunch of results under
	for _, bunch := range bunch_list {
		first_row := bunch[0]
		var parent_id string
		var present bool
		if first_row.ParentID == "" {
			parent_id = no_parent
		} else {
			is_excluded := excluded[first_row.ParentID] // warning: bool default value is being used here for rows not found
			if is_excluded {
				if tab.IgnoreMissingParents {
					slog.Debug("parent has been excluded and this bunch of results will become top-level")
				} else {
					slog.Debug("parent has been excluded so this bunch of results will also be excluded")
					continue
				}
			}

			parent_id, present = tab.ItemFkeyIndex[first_row.ParentID]
			if !present {
				// parent not found!
				// this is to be expected if we're excluding results, but
				// unless IgnoreMissingParents is explicitly set to true,
				// this is a programming error.
				if tab.IgnoreMissingParents {
					// all good, just set parent to the top level.
					// note: using IgnoreMissingParents may mask programming problems.
					parent_id = no_parent
				} else {
					// the parent, or one of its ancestors, may have been excluded by
					// this tab's filter, possibly in an earlier update: children
					// realised on demand arrive well after their parent. a result
					// whose parent has no row in this tab has no row either.
					// a parent missing from state entirely is still a programming error.
					if gui.App().HasResult(first_row.ParentID) {
						slog.Debug("parent has no row in this tab, excluding this bunch of results", "tab", tab.title, "parent", first_row.ParentID)
						continue
					}

					// no good. parent not found and IgnoreMissingParents is false. die.
					msg := "parent not found in index. it hasn't been inserted yet or has been excluded without IgnoreMissingParents set to 'true'"
					id := first_row.ID
					parent := first_row.ParentID
					slog.Error(msg, "id", id, "parent", parent, "num-exclusions", len(excluded), "ignore-missing-parents", tab.IgnoreMissingParents, "parent-was-excluded", is_excluded)
					panic("programming error")
				}
			}
		}

		// ---

		row_list, col_list := build_treeview_row(bunch, tab.column_list)
		tab.fill_status(row_list, snapshot)

		// todo: col_idx and col_list should be updated in-place.
		changed := !slices.Equal(column_titles(tab.column_list), column_titles(col_list))
		tab.column_list = col_list

		if created := set_tablelist_cols(col_list, tree.Tablelist); changed || !created.IsEmpty() {
			apply_column_layout(tab)
		}

		mark_sortable_columns(tab, row_list)

		child_idx := 0 // where in list of children to add this child (if is child)
		_insert_treeview_items(tree.Tablelist, parent_id, child_idx, row_list, col_list, tab.sortable_titles, tab.ItemFkeyIndex, tab.FkeyItemIndex)
		rows_inserted += len(row_list)
		tab.batch_count++
		for _, row := range row_list {
			fkey := tab.ItemFkeyIndex[row.Row["id"]]
			tab.row_cells[fkey] = row.Row
			tab.row_batch[fkey] = tab.batch_count
			tab.changed_rows = append(tab.changed_rows, fkey)
		}
		tab.needs_sort = tab.needs_sort || len(tab.known_layout.Sort) > 0

		// expand certain children if they've been tagged
		for _, result := range bunch {
			style_row(tab, tab.ItemFkeyIndex[result.ID], result)
			if result.Tags.Contains(core.TAG_SHOW_CHILDREN) {

				// don't expand if the item is marked as having no children or is lazily loaded
				ii, has_ii := result.Item.(core.ItemInfo)
				if has_ii && ii.ItemHasChildren() != core.ITEM_CHILDREN_LOAD_TRUE {
					continue
				}

				full_key := tab.ItemFkeyIndex[result.ID]
				tab.expanded_rows.Add(full_key)
			}
		}

		// rows awaiting an on-demand load get a placeholder child so they can be expanded.
		// inserting a first child marks its parent expanded, so these parents join the
		// collapse batch below.
		for _, result := range bunch {
			if has_unrealised_lazy_children(result) {
				fkey := tab.ItemFkeyIndex[result.ID]
				if insert_placeholder_row(tab, result.ID, fkey) {
					placeholder_parents.Add(fkey)
					placeholder_owners = append(placeholder_owners, result.ID)
				}
			}
		}
	}

	if rows_inserted > 0 {
		// one call for every placeholder: each `set_hidden` call lays the table out
		hide_placeholder_rows(tab, placeholder_owners)

		parents := mapset.NewSet[string]()
		for _, result := range result_list {
			if result.ParentID != "" {
				parents.Add(result.ParentID)
			}
		}

		// one batched collapse: each `collapse` call repaints the table, so
		// collapsing row by row makes large insertions visibly slow.
		to_collapse := placeholder_parents.ToSlice()
		for _, parent_id := range parents.ToSlice() {
			fkey, present := tab.ItemFkeyIndex[parent_id]
			if present && !tab.expanded_rows.Contains(fkey) && !placeholder_parents.Contains(fkey) {
				to_collapse = append(to_collapse, fkey)
			}
		}
		if len(to_collapse) > 0 {
			tree.CollapseFully2(to_collapse)
		}
	}

}

// calls `add_row_to_tree` on the Tk thread, blocking until it has run.
func AddRowToTree(gui *GUIUI, tab *GUITab, snapshot map[string]core.Result, id_list ...string) {
	gui.TkSync(func() {
		add_row_to_tree(gui, tab, snapshot, id_list...)
	})
}

// runs `fn` on the Tk thread and blocks until it has finished.
// every widget call must go through here unless it is already on the Tk thread.
// calling it from the Tk thread deadlocks.
func (gui *GUIUI) TkSync(fn func()) {
	var wg sync.WaitGroup
	wg.Add(1)
	tk.Async(func() {
		defer wg.Done()
		fn()
	})
	wg.Wait()
}

// updates the row for the result `id` in the given `tab`, re-highlighting and expanding it
// according to its tags.
// does nothing when the tab has no rows yet, or when the result has no row in this tab.
// `snapshot` is captured at notification time, so no result data is read from mutable app
// state.
// must be called on the Tk thread.
// panics if `id` is not in `snapshot`.
func update_row_in_tree(gui *GUIUI, tab *GUITab, snapshot map[string]core.Result, id string) {
	slog.Debug("gui.UpdateRow UPDATING ROW", "id", id)
	if len(tab.ItemFkeyIndex) == 0 {
		slog.Debug("gui tab failed to update row, tab has no rows to update yet", "tab", tab.title, "id", id)
		return
	}

	full_key, present := tab.ItemFkeyIndex[id]
	if !present {
		slog.Debug("gui failed to update row, row full key not found in row index", "id", id)
		return
	}

	result, in_snapshot := snapshot[id]
	if !in_snapshot {
		slog.Error("gui tab failed to update row, result with id not found in snapshot", "id", id)
		panic("programming error")
	}

	tree := tab.table_widj

	row_list, col_list := build_treeview_row([]core.Result{result}, tab.column_list)
	tab.fill_status(row_list, snapshot)

	if len(row_list) != 1 {
		slog.Error("gui failed to update row, result of building row should be precisely 1", "row-list", row_list)
		panic("")
	}
	row := row_list[0]

	mark_sortable_columns(tab, row_list)
	value_list := row_values(row, col_list, tab.sortable_titles)
	tab.needs_sort = tab.needs_sort || tab.sorts_differently(full_key, value_list)
	tree.Tablelist.RowConfigureText(full_key, value_list)
	tab.row_cells[full_key] = row.Row
	tab.changed_rows = append(tab.changed_rows, full_key)

	style_row(tab, full_key, result)

	if result.Tags.Contains(core.TAG_SHOW_CHILDREN) {
		tab.expand_row(full_key)
	}

	// placeholder upkeep: a row realised on demand loses its placeholder, one still
	// awaiting realisation keeps its expand affordance.
	if result.ChildrenRealised {
		remove_placeholder_row(tab, id)
	} else if has_unrealised_lazy_children(result) {
		if insert_placeholder_row(tab, id, full_key) {
			// a single row: no batching to be had
			hide_placeholder_rows(tab, []string{id})
			tab.table_widj.CollapseFully1(full_key)
		}
	}
}

// removes the row for the result `id` from the given `tab`.
// a result with no row in this tab is a no-op.
// must be called on the Tk thread.
// returns the full keys of every row below the row `fullkey`, depth first.
// must be called on the Tk thread.
func descendant_keys(tab *GUITab, fullkey string) []string {
	children, err := tab.table_widj.Tablelist.ChildKeys(fullkey)
	if err != nil {
		tab.draw_error("failed to list child rows", "fullkey", fullkey, "error", err)
		return nil
	}
	key_list := []string{}
	for _, child := range children {
		key_list = append(key_list, child)
		key_list = append(key_list, descendant_keys(tab, child)...)
	}
	return key_list
}

// deletes the row of the result `id`, and with it the rows below it, forgetting each.
// a row already deleted with its parent is ignored.
// must be called on the Tk thread.
func delete_row_in_tree_sync(tab *GUITab, id string) {
	fullkey, present := tab.ItemFkeyIndex[id]
	if !present {
		return
	}
	for _, key := range append(descendant_keys(tab, fullkey), fullkey) {
		item_id := tab.FkeyItemIndex[key]
		delete(tab.FkeyItemIndex, key)
		delete(tab.ItemFkeyIndex, item_id)
		delete(tab.placeholder_rows, item_id)
		delete(tab.row_cells, key)
		delete(tab.row_batch, key)
		tab.expanded_rows.Remove(key)
		tab.hidden_rows.Remove(key)
		tab.bold_rows.Remove(key)
		tab.styled_rows.Remove(key)
		tab.bars.Remove(item_id)
		delete(tab.row_statuses, item_id)
		if tab.gui.tooltip_cell.fkey == key {
			tab.gui.hide_tooltip()
		}
	}
	if err := tab.table_widj.Delete2(fullkey); err != nil {
		tab.draw_error("failed to delete row", "id", id, "error", err)
	}
}

// rebuilds the menu bar from scratch.
// the menu is built from app state, so call this after that state changes.
// todo: the menu should update itself rather than needing to be rebuilt.
func (gui *GUIUI) RebuildMenu() {
	gui.TkSync(func() {
		gui.mw.SetMenu(build_menu(gui, gui.mw))
	})
}

// sets the bold font from that of the tables, and installs desktop-standard keybindings on every Entry
// widget.
// call it once, after the first tab has been created.
// failures are logged, not returned.
//
// the Entry bindings are set at the class level, so they apply to current and future
// widgets. Tk's defaults follow Emacs conventions, where Ctrl+A means 'home' and
// Ctrl+Backspace does nothing.
func (gui *GUIUI) ApplyTablelistStyling() {
	gui.TkSync(func() {
		if len(gui.TabList) > 0 {
			// unsafe: the script holds a constant and a widget id.
			err := tk.MainInterp().UnsafeEval(fmt.Sprintf("font configure %s {*}[font actual [%s cget -font]] -weight bold", GUI_FONT_BOLD, gui.TabList[0].table_widj.Tablelist.Id()))
			if err != nil {
				slog.Warn("failed to set the bold font of tables", "error", err)
			}
		}

		// unsafe: the script is a constant.
		_, err := tk.MainInterp().UnsafeEvalAsString(`
			foreach class {Entry TEntry} {
				bind $class <Control-Key-a> {%W selection range 0 end; break}
				bind $class <Control-BackSpace> {
					if {[%W selection present]} {
						%W delete sel.first sel.last
					} else {
						set prev [tcl_wordBreakBefore [%W get] [%W index insert]]
						%W delete $prev insert
					}
					break
				}
				bind $class <Control-Delete> {
					if {[%W selection present]} {
						%W delete sel.first sel.last
					} else {
						%W delete insert [tcl_wordBreakAfter [%W get] [%W index insert]]
					}
					break
				}
			}
		`)
		if err != nil {
			slog.Warn("failed to apply Entry keybindings", "error", err)
		}
	})
}

// ---

// creates a form for the given `service`,
// binds the given `initial_data`, if any,
// opens the details pane,
// renders a GUI version of the form.
func (tab *GUITab) OpenForm(service core.Service, initial_data []core.KeyVal) {
	form := core.MakeForm(service)
	form.Update(initial_data)

	tab.gui.TkSync(func() {
		tab.empty_details()

		tab.OpenDetails()
		parent := tab.details_widj
		tab.GUIForm = RenderServiceForm(tab.gui, parent, form)
	})
}

// closes the open form. Properties is shown again when it was open before.
// must be called on the Tk thread.
func (tab *GUITab) close_form() {
	tab.GUIForm = nil
	if tab.properties_open {
		tab.show_properties()
		return
	}
	tab.empty_details()
	tab.CloseDetails()
}

func (tab *GUITab) CloseForm() {
	tab.gui.TkSync(func() {
		tab.close_form()
	})
}

//

func NewWindow(gui *GUIUI) *Window {
	mw := &Window{}
	mw.Window = tk.RootWindow()
	mw.SetSizeN(1200, 800)
	mw.SetMenu(build_menu(gui, mw))

	// paned window holds main content and theme editor
	paned := tk.NewPaned(mw, tk.Horizontal)

	// the notebook is considered the 'main' content area
	mw.tabber = tk.NewNotebook(paned)

	mw.theme_editor_frame = new_theme_editor_frame(paned)

	main_content_weight := 4
	paned.AddWidget(mw.tabber, main_content_weight)

	status_layout := tk.NewHPackLayout(mw)
	mw.status_bar = tk.NewLabel(status_layout, "")
	mw.status_bar.BindEvent("<Button-1>", func(*tk.Event) { gui.click_status() })
	mw.newer_version = tk.NewLabel(status_layout, "")
	mw.newer_version.BindEvent("<Button-1>", func(*tk.Event) { gui.open_link(gui.App().State().GetKeyVal("app.update-url")) })
	mw.log_count = tk.NewLabel(status_layout, "")
	mw.log_count.BindEvent("<Button-1>", func(*tk.Event) { gui.open_counted_log() })
	status_layout.AddWidgetEx(mw.status_bar, tk.FillX, true, 0)
	status_layout.AddWidget(mw.newer_version)
	status_layout.AddWidget(mw.log_count)

	vbox := tk.NewVPackLayout(mw)
	vbox.AddWidgetEx(paned, tk.FillBoth, true, 0)
	vbox.AddWidgetEx(status_layout, tk.FillX, false, 0)

	return mw
}

// a unit of work for the service worker: a fn to run and a `done` callback to handle its
// result, such as releasing a `WaitGroup`.
// these go on the `service_chan` channel, which has a size of 1, making a serial queue so
// services run one at a time.
type service_work struct {
	fn   func() core.ServiceResult
	done func(core.ServiceResult)
}

// the GUI itself.
// observes an app's state and renders its results across one or more tabs.
type GUIUI struct {
	app *core.App

	offscreen_warned sync.Once // the display's inability to paint off screen is warned about once

	TabList      []*GUITab
	tab_idx      map[string]string
	widget_ref   map[string]any
	service_chan chan service_work

	lazy_loads_in_flight mapset.Set[string] // result IDs whose children are being loaded

	WG *sync.WaitGroup

	log        *log_pane                // the log tab. nil until `AddLogTab`. belongs to the Tk thread
	row_counts map[string]core.LogCount // result ID => messages about it and the results below it. belongs to the Tk thread
	log_total  core.LogCount            // messages about everything. belongs to the Tk thread
	log_queued atomic.Bool              // the log is to be drawn and has not been yet
	log_drawn  atomic.Uint64            // the version of the log that is shown, see `core.App.LogVersion`

	has_window atomic.Bool // `mw` is set

	item_jobs    map[string]core.JobInfo // result ID => the job about it, when last drawn. belongs to the Tk thread
	status_list  []core.StatusText       // what providers said, when last drawn. empty while a job runs. belongs to the Tk thread
	jobs_queued  atomic.Bool             // the jobs are to be drawn and have not been yet
	jobs_drawn   atomic.Uint64           // the version of the jobs that is shown, see `core.App.JobsVersion`
	tooltip_cell cell_ref                // the cell whose text is shown or about to be. belongs to the Tk thread

	buttons_queued atomic.Bool // the buttons on tabs are to be updated and have not been yet

	callbacks serial_queue // calls to the functions providers gave, made off the Tk thread

	menu_bar     *tk.Menu
	menus        map[string]*bar_menu // those in the menu bar, by name
	columns_menu *tk.Menu             // "View > Columns"
	bound_keys   map[string]string    // the keys of menu items, Tk's name => the item's name
	about        *about_window        // nil when it is not open

	theme Theme // the one in use. belongs to the Tk thread once the GUI has started

	mw *Window // 'main window', intended to be the gui 'root' from where we can reach all gui elements

	// asks the user to confirm `message`, returning `true` when they do.
	// called on the Tk thread. replace it to answer confirmations without a person, as in tests.
	Confirm func(title string, message string) bool

	// tells the user a service they started failed. called on the Tk thread. replace it to
	// observe failures without a person, as in tests.
	ReportError func(title string, message string)

	// told the name of the theme the user chooses. called off the Tk thread, one at a time.
	OnThemeChange func(name string)

	// opens a menu at a place on the screen. called on the Tk thread. replace it to observe menus
	// without a person, as in tests: an open menu waits for one.
	PopupMenu func(menu *tk.Menu, x int, y int)

	// runs a function on the Tk thread without waiting for it. `tk.Async` unless replaced in
	// a test with no Tk main loop.
	async func(func())
}

var _ core.StateObserver = (*GUIUI)(nil)

func (gui *GUIUI) App() *core.App {
	return gui.app
}

// started at GUI init, it pulls work off the `gui.service_chan` channel,
// runs `service_work.fn()`,
// then dispatches `done()` back onto the Tk thread via tk.Async so any UI updates happen safely.
func (gui *GUIUI) service_worker() {
	for work := range gui.service_chan {
		result := work.fn()
		if work.done != nil {
			gui.async(func() {
				work.done(result)
			})
		}
	}
}

// realises the lazy children of the result with `result_id` off the Tk thread.
// the loaded children arrive through the usual state-change notifications.
// a request for a result that is gone, already realised, not lazy, or already
// loading is ignored.
func (gui *GUIUI) realise_lazy_children(result_id string) {
	result := gui.App().GetResult(result_id)
	if result == nil || !has_unrealised_lazy_children(*result) {
		return
	}

	if !gui.lazy_loads_in_flight.Add(result_id) {
		// a load for this result is already in flight
		return
	}

	go func() {
		defer gui.lazy_loads_in_flight.Remove(result_id)
		_, err := core.Children(gui.App(), *result)
		if err != nil {
			slog.Error("failed to realise children", "id", result_id, "error", err)
		}
	}()
}

// queues `service` to be called with `args` and returns immediately.
// `done` is called with the result on the Tk thread, so it may touch widgets.
// services run one at a time, in the order they are queued.
// a failed service is logged and reported to the user, see `GUIUI.ReportError`.
func (gui *GUIUI) RunService(service core.Service, args core.ServiceFnArgs, done func(core.ServiceResult)) {
	gui.service_chan <- service_work{
		fn: func() core.ServiceResult {
			return core.CallServiceFnWithArgs(gui.App(), service, args)
		},
		done: func(result core.ServiceResult) {
			if result.Err != nil {
				slog.Info("service failed", "service", service.ID, "error", result.Err)
				if gui.ReportError != nil {
					gui.ReportError(service.Label, result.Err.Error())
				}
			}
			if done != nil {
				done(result)
			}
		},
	}
}

// asks the user to confirm calling `service` with `args` when the service declares a
// confirmation, then queues it with `RunService`. declining queues nothing.
// must be called on the Tk thread, as the confirmation dialog is.
func (gui *GUIUI) ConfirmAndRunService(service core.Service, args core.ServiceFnArgs, done func(core.ServiceResult)) {
	message := service.ConfirmMessage(gui.App(), args)
	if message != "" && !gui.Confirm(service.Label, message) {
		slog.Debug("service declined by user", "service", service.ID)
		return
	}
	gui.RunService(service, args, done)
}

// calls `service` with `arg_list` as choosing it from a menu does. a service needing more opens a form, otherwise
// it is confirmed when it declares a confirmation and then queued.
// must be called on the Tk thread.
func (gui *GUIUI) invoke_service(service core.Service, arg_list ...core.KeyVal) {
	if !service.NeedsInput(arg_list...) {
		gui.ConfirmAndRunService(service, core.ServiceFnArgs{ArgList: arg_list}, nil)
		return
	}
	// opening a form waits for the Tk thread, so it leaves it first
	tab := gui.current_tab()
	go tab.OpenForm(service, arg_list)
}

// calls `service` on the `selected` results, as choosing it from their context menu does.
// a service needing more input than the selection opens a form with the selection filled
// in, otherwise it is confirmed when it declares a confirmation and then queued.
// must be called on the Tk thread.
func (gui *GUIUI) InvokeSelectionService(service core.Service, selected []core.Result) {
	args := core.SelectionArgs(service, selected)
	if !service.NeedsInput() {
		gui.ConfirmAndRunService(service, args, nil)
		return
	}
	tab := gui.current_tab()
	go tab.OpenForm(service, args.ArgList)
}

// blocks until the app is idle: every queued service has run, no background job is
// running, no children are being loaded, every state update has been applied and the GUI
// has caught up with it.
// work started by any of those is waited for too, so tests can assert afterwards without
// sleeping. a provider must run background work as a job for it to be waited on.
func (gui *GUIUI) WaitForIdle() {
	for {
		gui.WaitForServices()
		gui.App().WaitForJobs()
		for gui.lazy_loads_in_flight.Cardinality() > 0 {
			time.Sleep(5 * time.Millisecond)
		}
		gui.App().Flush()
		gui.TkSync(func() {}) // runs after any table updates already queued on the Tk thread

		for !gui.log_caught_up() || !gui.jobs_caught_up() || !gui.callbacks.idle() || gui.sorting_queued() {
			time.Sleep(2 * time.Millisecond)
		}

		if len(gui.service_chan) == 0 && len(gui.App().Jobs()) == 0 && gui.lazy_loads_in_flight.Cardinality() == 0 {
			return
		}
	}
}

// returns `true` when a table is waiting to be sorted again.
func (gui *GUIUI) sorting_queued() bool {
	queued := false
	gui.TkSync(func() {
		queued = slices.ContainsFunc(gui.TabList, func(tab *GUITab) bool { return tab.sort_queued })
	})
	return queued
}

// pushes a no-op job onto the service worker channel and blocks until it completes,
// guaranteeing all previously queued work has finished.
func (gui *GUIUI) WaitForServices() {
	var wg sync.WaitGroup
	wg.Add(1)
	gui.service_chan <- service_work{
		fn:   func() core.ServiceResult { return core.ServiceResult{} },
		done: func(core.ServiceResult) { wg.Done() },
	}
	wg.Wait()
}

// updates every tab to match the change between the two snapshots.
// the changed results are deep-copied, so this observer is isolated from later state
// modifications made by other observers or by the time the Tk callback runs.
// the table is updated asynchronously and this returns before it has happened: updating
// synchronously would deadlock when a Tk callback triggers the state update that lands
// here.
func (gui *GUIUI) OnResultsChanged(old_snapshot, new_snapshot *core.Snapshot) {
	gui.queue_update_buttons()
	gui.queue_draw_jobs() // the status bar follows state too

	diff := core.DiffResults(old_snapshot, new_snapshot)

	if len(diff.Added) == 0 && len(diff.Modified) == 0 && len(diff.Deleted) == 0 {
		return
	}

	// a partial snapshot of just the changed results
	snapshot := make(map[string]core.Result, len(diff.Added)+len(diff.Modified))
	for _, id := range diff.Added {
		if r := new_snapshot.GetResult(id); r != nil {
			snapshot[id] = clone.Clone(*r)
		}
	}
	for _, id := range diff.Modified {
		if r := new_snapshot.GetResult(id); r != nil {
			snapshot[id] = clone.Clone(*r)
		}
	}

	tk.Async(func() {
		for _, tab := range gui.TabList {
			if len(diff.Added) > 0 {
				add_row_to_tree(gui, tab, snapshot, diff.Added...)
			}
			for _, id := range diff.Modified {
				update_row_in_tree(gui, tab, snapshot, id)
			}
			for _, id := range diff.Deleted {
				delete_row_in_tree_sync(tab, id)
			}
		}
		for _, tab := range gui.TabList {
			if tab.properties != nil && slices.Contains(slices.Concat(diff.Added, diff.Modified, diff.Deleted), tab.properties_id) {
				tab.draw_properties()
			}
		}
		for _, tab := range gui.TabList {
			tab.search_again()
			tab.sort_again()
			tab.draw_empty_message()
		}
		if len(diff.Added)+len(diff.Deleted) > 0 && gui.mw != nil {
			// a message may be about a result that was not there to count it against, or to name
			gui.draw_counts()
			gui.name_log_rows()
			for _, tab := range gui.TabList {
				tab.draw_bars()
			}
		}
	})
}

// handles an action dispatched by a provider.
// panics on an action type the GUI does not handle.
func (gui *GUIUI) OnAction(action core.Action) {
	switch action.Type {
	case core.ACTION_SWITCH_TAB:
		gui.SetActiveTab(action.Payload.(string))
	case core.ACTION_OPEN_PROPERTIES:
		gui.TkSync(func() { gui.current_tab().OpenProperties(action.Payload.(string)) })
	case core.ACTION_SEARCH_TAB:
		gui.TkSync(func() { gui.search_tab(action.Payload.(core.TabSearch)) })
	case core.ACTION_JOBS_CHANGED:
		gui.queue_draw_jobs()
	case core.ACTION_LOG_CHANGED:
		gui.queue_draw_log()
	case core.ACTION_FLUSH:
		// nothing to do
	default:
		panic(fmt.Sprintf("unhandled action type: %s", action.Type))
	}
}

// returns the tab with the given `title`, or nil when there is none.
func (gui *GUIUI) GetTab(title string) *GUITab {
	for _, tab := range gui.TabList {
		if title == tab.title {
			return tab
		}
	}
	return nil
}

func (gui *GUIUI) AddTab(title string, filter core.ViewFilter) {
	gui.TkSync(func() {
		AddTab(gui, title, filter)
	})
}

// brings the tab with the given `title` to the front.
// an unknown title is logged and nothing changes.
// must be called on the Tk thread.
func (gui *GUIUI) set_active_tab(title string) {
	slog.Debug("setting active tab", "title", title)
	tab_id, exists := gui.tab_idx[title]
	if !exists {
		slog.Error("tab not found in index, cannot set active tab", "title", title)
		return
	}
	widj, exists := tk.LookupWidget(tab_id)
	if !exists {
		slog.Error("widget with id not found. cannot set active tab", "title", title, "id", tab_id)
		return
	}
	gui.mw.tabber.SetCurrentTab(widj)
}

// calls `set_active_tab` on the Tk thread, blocking until it has run.
func (gui *GUIUI) SetActiveTab(title string) {
	gui.TkSync(func() { gui.set_active_tab(title) })
}

/*
# example code for adding hyperlinks into tablelist. untested

package require tablelist

# Create a tablelist widget
tablelist::tablelist .tl -columns {0 "Column 1" 0 "Column 2"} -height 10
pack .tl -fill both -expand true

# Create a hyperlink-like button
set hyperlink [button .link -text "Visit Website" \
    -relief flat -highlightthickness 0 -background white \
    -activebackground white -foreground blue \
    -activeforeground purple -cursor hand2 \
    -command {exec xdg-open https://example.com}]

# Add the button to a cell
.tl insert end [list "Row 1" $hyperlink]

# Embed the hyperlink-like button into the cell
.tl cellconfigure 0 1 -window $hyperlink
*/

// returns `true` when the version `patch_level` of Tk, "8.6.16", can keep a table that is
// painted off screen up to date.
// Tk 8.6.11 to 8.6.13 discard the events of X extensions, and off-screen painting copies
// a table to the screen when such an event says it changed. A table would never change on
// screen after it is first shown.
func tk_paints_offscreen(patch_level string) bool {
	return !slices.Contains([]string{"8.6.11", "8.6.12", "8.6.13"}, patch_level)
}

// paints the table of `tab` off screen, header, body and separators together, so an
// expand or collapse appears in one step rather than row by row. see
// `tk.OffscreenWindowPath`.
// a display without the X Composite extension is left as it is, with a message, once.
// so is one used with a version of Tk that `tk_paints_offscreen` rules out.
// `BW_OFFSCREEN=0` in the environment leaves every display as it is.
// must be called on the Tk thread.
func (gui *GUIUI) offscreen_table(tab *GUITab) {
	if os.Getenv("BW_OFFSCREEN") == "0" {
		return
	}
	if !tk.OffscreenSupported() {
		gui.offscreen_warned.Do(func() {
			slog.Info("display cannot paint off screen, tables may flicker")
		})
		return
	}
	// unsafe: the script is a literal.
	patch_level, err := tk.MainInterp().UnsafeEvalAsString("set tk_patchLevel")
	if err != nil {
		slog.Error("failed to read the version of Tk", "error", err)
	}
	if !tk_paints_offscreen(patch_level) {
		gui.offscreen_warned.Do(func() {
			slog.Info("this version of Tk cannot paint off screen, tables may flicker", "tk", patch_level)
		})
		return
	}
	ok, err := tk.OffscreenWindowPath(tab.table_widj.Tablelist.Id())
	if err != nil {
		slog.Error("failed to paint table off screen", "tab", tab.title, "error", err)
	} else if !ok {
		slog.Info("table is not painted off screen and may flicker", "tab", tab.title)
	}
}

func (gui *GUIUI) Show() {
	gui.TkSync(func() {
		gui.mw.ShowNormal()
	})
}

// quits Tk and releases the GUI's wait group, unblocking whoever is waiting on it.
func (gui *GUIUI) Stop() {
	slog.Debug("stopping gui")
	tk.Quit()
	// tk.Quit() is async. a short pause prevents:
	//   'panic: error: script: "destroy .", error: "invalid command name \"destroy\""'
	time.Sleep(5 * time.Millisecond)
	gui.WG.Done()
}

// copies tablelist and the other tcl/tk scripts from `src` into `dst_root`, replacing
// whatever was there, and returns the directory they were written to.
// the scripts are embedded in the binary but tcl/tk cannot read a virtual filesystem, so
// they must exist on disk.
func install_scripts(src fs.FS, dst_root string) (string, error) {
	src_root := "."

	dst := filepath.Join(dst_root, "tcl-tk")
	err := os.RemoveAll(dst)
	if err != nil {
		slog.Error("failed to replace application tcl-tk directory", "path", dst)
		return dst, err
	}

	return dst, fs.WalkDir(src, src_root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel_path, err := filepath.Rel(src_root, path) // "/path/to/fs/." => "/path/to/fs/./tcl-tk"
		if err != nil {
			return err
		}
		target_path := filepath.Join(dst_root, rel_path)

		if d.IsDir() {
			return os.MkdirAll(target_path, 0755)
		}

		src_file, err := src.Open(path)
		if err != nil {
			return err
		}
		defer src_file.Close()

		dst_file, err := os.Create(target_path)
		if err != nil {
			return err
		}
		defer dst_file.Close()

		_, err = io.Copy(dst_file, src_file)
		return err
	})
}

// installs the tcl/tk scripts, starts Tk on its own thread and builds the main window.
// returns a `WaitGroup` that is done once the GUI is ready to use.
// panics if the scripts cannot be installed.
func (gui *GUIUI) Start() *sync.WaitGroup {
	var init_wg sync.WaitGroup
	init_wg.Add(1)

	tcl_tk_path, err := install_scripts(TCLTK_FS, gui.App().DataDir())
	if err != nil {
		panic("failed to install tcl scripts")
	}

	// tcl/tk init
	go func() {
		// Tcl state belongs to the OS thread that creates the interpreter. Without the lock,
		// the scheduler can move this goroutine to another thread between `tk.Init` and
		// `tk.MainLoop`, and an eval there fails or crashes inside Tcl.
		runtime.LockOSThread()
		err = tk.Init()
		if err != nil {
			slog.Error("failed to init tk", "error", err)
			panic("environment error")
		}
		tk.SetErrorHandle(core.PanicOnErr)

		// tablelist: https://www.nemethi.de
		// ttkthemes: https://ttkthemes.readthedocs.io/en/latest/loading.html#tcl-loading
		slog.Info("tcl/tk", "tcl", tk.TclVersion(), "tk", tk.TkVersion())

		// --- configure path
		// todo: fix environment so this isn't necessary

		// prepend a directory to the TCL `auto_path`,
		// where custom tcl/tk code can be loaded.
		tk.SetAutoPath(tcl_tk_path)

		// unsafe: the script is a constant.
		_, err := tk.MainInterp().UnsafeEvalAsString(`
# has no package
#source tcl-tk/widgettree/widgettree.tcl # disabled 2024-09-15: 'invalid command name "console"'

# $auto_path doesn't seem to work until searched

# tablelist/scaleutil is doing crazy fucking things
# like peering into running processes looking for and calling
# xfconf-query, gsettings, xrdb, xrandr etc.
# shortcircuit it's logic by giving it what it wants up front.
# we'll deal with it later.
set ::tk::scalingPct 100`)
		core.PanicOnErr(err)

		// unsafe: the script is a constant.
		_, err = tk.MainInterp().UnsafeEvalAsString(`
package require Tablelist 7.6`)
		core.PanicOnErr(err) // "panic: error: NULL main window" happens here

		// unsafe: the script holds a constant.
		_, err = tk.MainInterp().UnsafeEvalAsString("font create " + GUI_FONT_BOLD + " {*}[font actual TkDefaultFont] -weight bold")
		core.PanicOnErr(err)

		// a Tcl error raised at idle or timer time otherwise opens Tk's modal error dialog,
		// whose nested event loop runs the whole application from inside it.
		_, err = tk.MainInterp().CreateAction("::bw::log_background_error", func(args []string) {
			if len(args) >= 2 {
				slog.Error("tcl background error", "error", args[0], "trace", args[1])
			}
		})
		core.PanicOnErr(err)
		// unsafe: the script is a constant.
		_, err = tk.MainInterp().UnsafeEvalAsString(`
proc ::bw::bgerror {msg options} {
    ::bw::log_background_error $msg [dict get $options -errorinfo]
    # an error between a table's setbusycursor and restorecursor would leave the busy
    # cursor on for good. the restore waits for the event loop, as this handler can run
    # inside the idle tasks of a later setbusycursor.
    after 0 {
        foreach ns [namespace children ::tablelist ns*] {
            set win [string range [namespace tail $ns] 2 end]
            if {[winfo exists $win]} {
                catch {$win restorecursor}
            }
        }
    }
}
interp bgerror {} ::bw::bgerror`)
		core.PanicOnErr(err)

		// changes to tablelist's behaviour, see the file for each.
		// `BW_TABLELIST_PATCHES=0` in the environment runs tablelist as shipped, for comparison.
		if os.Getenv("BW_TABLELIST_PATCHES") != "0" {
			// unsafe: the script is a constant and a quoted path.
			_, err = tk.MainInterp().UnsafeEvalAsString("source " + tk.Quote(filepath.Join(tcl_tk_path, "tablelist-patches", "patches.tcl")))
			core.PanicOnErr(err)
		}

		for _, name := range []string{"theme.tcl", "tooltip.tcl", "progress.tcl"} {
			// unsafe: the script is a constant and a quoted path.
			_, err = tk.MainInterp().UnsafeEvalAsString("source " + tk.Quote(filepath.Join(tcl_tk_path, "bw-widgets", name)))
			core.PanicOnErr(err)
		}

		gui.use_theme(gui.theme)

		// ---

		tk.MainLoop(func() {

			mw := NewWindow(gui)
			gui.mw = mw
			gui.has_window.Store(true)
			gui.draw_log()
			gui.draw_jobs()
			tk.BindEvent(".", "<Escape>", func(*tk.Event) { gui.current_tab().close_details_if_open() })

			gui.configure_theme_editor()

			mw.SetTitle(gui.App().State().GetKeyVal("bw.app.name"))
			mw.Center(nil)
			mw.OnClose(func() bool {
				gui.Stop()
				return true
			})

			init_wg.Done()
		})
	}()

	return &init_wg
}

func popup_menu(menu *tk.Menu, x int, y int) {
	if err := tk.PopupMenu(menu, x, y); err != nil {
		slog.Error("failed to open menu", "error", err)
	}
}

func MakeGUI(app *core.App, wg *sync.WaitGroup) *GUIUI {
	wg.Add(1)

	gui := &GUIUI{
		tab_idx:              map[string]string{},
		widget_ref:           map[string]any{},
		service_chan:         make(chan service_work, 1),
		lazy_loads_in_flight: mapset.NewSet[string](),
		WG:                   wg,
		app:                  app,
		async:                tk.Async,
		theme:                theme_list[0],
		PopupMenu:            popup_menu,
	}
	gui.Confirm = func(title string, message string) bool {
		answer, err := tk.MessageBox(nil, title, title, message, "no", tk.MessageBoxIconQuestion, tk.MessageBoxTypeYesNo)
		if err != nil {
			slog.Error("failed to ask for confirmation", "error", err)
			return false
		}
		return answer == "yes"
	}
	gui.ReportError = func(title string, message string) {
		tk.MessageBox(nil, title, title, message, "ok", tk.MessageBoxIconWarning, tk.MessageBoxTypeOk)
	}
	go gui.service_worker()
	return gui
}
