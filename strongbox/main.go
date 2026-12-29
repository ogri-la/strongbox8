package main

import (
	"bw/bw"
	"bw/core"
	"bw/http_utils"
	"bw/ui"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	strongbox "strongbox/src"

	"sync"
	"time"

	"log/slog"

	"github.com/lmittmann/tint"
	"github.com/visualfc/atk/tk"
)

func stderr(msg string) {
	fmt.Fprintln(os.Stderr, msg)
}

// the logging levels a user can choose with `--verbosity`.
var LOGGING_LEVEL_MAP = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

// what the user asked for on the command line.
type cli_opts struct {
	logging_level slog.Level // INFO by default
	version       bool       // print the version and exit
	debug         bool       // write a log file
}

// returns the options in the command line arguments `args`.
// returns an error for an unknown flag or logging level.
func parse_args(args []string) (cli_opts, error) {
	fs := flag.NewFlagSet("strongbox", flag.ContinueOnError)
	verbosity := fs.String("verbosity", "info", "level is one of 'debug', 'info', 'warn', 'error'")
	version := fs.Bool("version", false, "print the version and exit")
	debug := fs.Bool("debug", false, "set the verbosity to 'debug' and write a log file that is safe to share")
	if err := fs.Parse(args); err != nil {
		return cli_opts{}, err
	}
	level, present := LOGGING_LEVEL_MAP[*verbosity]
	if !present {
		return cli_opts{}, fmt.Errorf("unknown verbosity level: %s", *verbosity)
	}
	if *debug {
		level = slog.LevelDebug
	}
	return cli_opts{logging_level: level, version: *version, debug: *debug}, nil
}

// returns a logger writing messages at `level` and above to `w`, without colour when the
// environment variable `NO_COLOR` is set and not empty, see https://no-color.org
func make_logger(w io.Writer, level slog.Level, getenv func(string) string) *slog.Logger {
	return slog.New(tint.NewTextHandler(w, &tint.Options{Level: level, NoColor: getenv("NO_COLOR") != ""}))
}

// returns a logger writing what `logger` does and, whatever its level, every message to a new log
// file in `data_dir`, but those about drawing the GUI, with the path of the file.
func with_log_file(logger *slog.Logger, data_dir string) (*slog.Logger, string, error) {
	log_file, err := core.OpenLogFile(core.LogDir(data_dir), "strongbox", strongbox.VERSION)
	if err != nil {
		return logger, "", err
	}
	return slog.New(slog.NewMultiHandler(logger.Handler(), log_file.Handler(ui.IsDrawMessage))), log_file.Path, nil
}

// reads the command line flags and sets the default logger.
// exits with a status of 1 when the flags cannot be read, and of 0 after printing the
// version when that is asked for.
func handle_flags() cli_opts {
	opts, err := parse_args(os.Args[1:])
	if err != nil {
		stderr(err.Error())
		os.Exit(1)
	}
	if opts.version {
		fmt.Println("strongbox " + strongbox.VERSION)
		os.Exit(0)
	}
	slog.SetDefault(make_logger(os.Stderr, opts.logging_level, os.Getenv))
	return opts
}

// the widest a column grows to show its values, in characters.
// Tablelist's character is the width of "0", wider than most letters, so 30 shows about
// 40 letters of a name: about 99% of catalogue addon names. the versions follow strongbox 7.
const (
	name_max_width     = 30
	desc_max_width     = 100
	tags_max_width     = 20
	version_max_width  = 25
	combined_max_width = 30 // a version prefixed with "(ignored) " or "(pinned) "
)

// returns the names of the patches in the game version of the result `r`.
func patch_names(r core.Result) string {
	if item, ok := r.Item.(core.ItemInfo); ok {
		return strongbox.PatchNameList(item.ItemMap()["game-version"])
	}
	return ""
}

// the installed tab's column declarations, by column key. a key not present is a fit
// column with no maximum width.
// the description is the stretch column: its values are prose, so it gives up width first.
var installed_column_attrs = map[string]ui.UIColumn{
	core.ITEM_FIELD_NAME: {MaxWidth: name_max_width},
	core.ITEM_FIELD_DESC: {Stretch: true, MinWidth: 20, MaxWidth: desc_max_width},
	"tags":               {MaxWidth: tags_max_width, FilterTab: strongbox.TAB_LABEL_SEARCH},
	"installed-version":  {MaxWidth: version_max_width},
	"available-version":  {MaxWidth: version_max_width},
	"combined-version":   {MaxWidth: combined_max_width},
	"game-version":       {TooltipFn: patch_names},
	"starred":            {ServiceIDs: []string{strongbox.SERVICE_ID_STAR_ADDON, strongbox.SERVICE_ID_UNSTAR_ADDON}},
}

// returns the installed tab's columns, showing those named in `selected_columns`.
func installed_columns(selected_columns []string) []ui.UIColumn {
	shown := strongbox.SelectedColumnKeys(selected_columns)
	column_list := []ui.UIColumn{}
	for _, key := range strongbox.InstalledColumnKeys() {
		col := installed_column_attrs[key]
		col.Title = key
		col.Hidden = !slices.Contains(shown, key)
		column_list = append(column_list, col)
	}
	return column_list
}

// the columns the user can start from in the installed tab.
func installed_presets() []ui.ColumnPreset {
	return []ui.ColumnPreset{
		{Name: "Default", Columns: strongbox.SelectedColumnKeys(strongbox.COL_LIST_DEFAULT)},
		{Name: "Skinny", Columns: strongbox.SelectedColumnKeys(strongbox.COL_LIST_SKINNY)},
		{Name: "Fat", Columns: strongbox.SelectedColumnKeys(strongbox.COL_LIST_FAT)},
	}
}

// returns the layout of the installed tab kept in `prefs`.
func installed_layout(prefs strongbox.Preferences) ui.TableLayout {
	layout := ui.TableLayout{Columns: strongbox.SelectedColumnKeys(prefs.SelectedColumns)}
	for _, sort := range prefs.SortColumns {
		layout.Sort = append(layout.Sort, ui.SortColumn{Column: strongbox.COL_KEY_MAP[sort.Column], Descending: sort.Descending})
	}
	return layout
}

// keeps `layout` as the user's choice for the installed tab.
func save_installed_layout(app *core.App, layout ui.TableLayout) {
	strongbox.SetInstalledColumns(app, layout.Columns, sort_preferences(layout.Sort))
}

// returns the search tab's columns. the description is the stretch column.
func search_columns() []ui.UIColumn {
	return []ui.UIColumn{
		{Title: "starred", ServiceIDs: []string{strongbox.SERVICE_ID_STAR_CAT_ADDON, strongbox.SERVICE_ID_UNSTAR_CAT_ADDON}},
		{Title: "install", ServiceIDs: []string{strongbox.SERVICE_ID_INSTALL_CAT_ADDON}},
		{Title: "source"},
		{Title: core.ITEM_FIELD_NAME, MaxWidth: name_max_width},
		{Title: core.ITEM_FIELD_DESC, Stretch: true, MinWidth: 30, MaxWidth: desc_max_width},
		{Title: "tags", MaxWidth: tags_max_width, FilterTab: strongbox.TAB_LABEL_SEARCH},
		{Title: core.ITEM_FIELD_DATE_UPDATED},
		{Title: "downloads"},
	}
}

// returns the layout of the search tab kept in `prefs`.
func search_layout(prefs strongbox.Preferences) ui.TableLayout {
	layout := ui.TableLayout{Columns: prefs.SearchColumns}
	for _, sort := range prefs.SearchSortColumns {
		layout.Sort = append(layout.Sort, ui.SortColumn{Column: sort.Column, Descending: sort.Descending})
	}
	return layout
}

// returns `sort_list` as the settings keep it.
func sort_preferences(sort_list []ui.SortColumn) []strongbox.SortPreference {
	out := []strongbox.SortPreference{}
	for _, sort := range sort_list {
		out = append(out, strongbox.SortPreference{Column: sort.Column, Descending: sort.Descending})
	}
	return out
}

// returns the files tab's columns. the name is the only one shown, so it stretches.
func files_columns() []ui.UIColumn {
	return []ui.UIColumn{
		{Title: core.ITEM_FIELD_NAME, Stretch: true, MinWidth: 30},
		{Title: "ns", Hidden: true},
	}
}

// what a test replaces to run strongbox without a network or a person.
// a zero value runs strongbox as normal.
type gui_opts struct {
	transport    http.RoundTripper                // answers every HTTP request. nil uses the caching transport
	confirm      func(title, message string) bool // answers confirmations. nil asks the user
	report_error func(title, message string)      // receives failed services. nil tells the user
	log_file     string                           // the path of the log file being written, if there is one
}

// builds the whole application: starts boardwalk, builds the GUI and its tabs, registers
// the providers and applies the user's column preferences.
// returns the GUI without waiting on it, so tests can drive it.
// panics if the strongbox provider fails to start.
func main_gui(opts gui_opts) *ui.GUIUI {
	tk.SetDebugHandle(func(script string) {
		slog.Debug(ui.TK_SCRIPT_MESSAGE, "script", script)
	})
	tk.SetErrorHandle(func(err error) {
		slog.Error("tk", "error", err)
		debug.PrintStack()
	})

	app := core.Start() // start boardwalk
	slog.SetDefault(slog.New(app.LogHandler(slog.Default().Handler())))
	app.State().SetKeyAnyVal(core.KV_LOG_FILE, opts.log_file)
	if opts.log_file != "" {
		slog.Info("writing a log file", "path", opts.log_file)
	}
	// the token is read here, once, and sent only to GitHub's API by the HTTP transport
	strongbox.RegisterGithubToken(app, os.Getenv)
	if opts.transport != nil {
		app.SetNetwork(opts.transport) // keeps redirects and the egress policy
		// fixtures change between steps, and a cached response would hide the change
		if caching, ok := app.HTTPClient.Transport.(*http_utils.FileCachingRequest); ok {
			caching.MaxAge = time.Nanosecond
		}
	}
	// defer app.Stop() // don't do this. `main_gui` is called during testing

	// paths.
	// the data dir must point at strongbox before the gui starts, so the tk scripts are
	// installed in the right place. this duplicates what the provider does on start,
	// because provider start happens after both the app and the gui have started.
	paths := strongbox.GeneratePathMap(os.Getenv, core.HomePath(""))
	app.SetDataDir(paths["app.data-dir"])
	app.State().SetKeyAnyVal("app.config-dir", paths["app.config-dir"])

	// ----

	var ui_wg sync.WaitGroup

	gui := ui.MakeGUI(app, &ui_wg)
	if opts.confirm != nil {
		gui.Confirm = opts.confirm
	}
	if opts.report_error != nil {
		gui.ReportError = opts.report_error
	}
	app.AddObserver(gui)

	// read before the settings are loaded, so the window is never shown in another theme
	v7_paths := strongbox.GenerateV7Paths(os.Getenv, core.HomePath(""))
	gui.SetTheme(string(strongbox.SavedTheme(paths["strongbox.paths.cfg-file"], v7_paths.CfgFile)))
	gui.OnThemeChange = func(name string) { strongbox.SetGUITheme(app, name) }

	gui.Start().Wait() // installs tcl/tk scripts, starts boardwalk gui

	// --- init Strongbox

	gui.AddTab(strongbox.TAB_LABEL_INSTALLED, func(r core.Result) bool {
		if r.ParentID == "" {
			return r.NS == strongbox.NS_ADDONS_DIR
		}
		return true
	})
	addons_dir_tab := gui.GetCurrentTab()

	addons_dir_tab.SetStatus(strongbox.Status)
	addons_dir_tab.SetColumnAttrs(installed_columns(strongbox.COL_LIST_DEFAULT))

	// --- search catalogue tab

	gui.AddTab(strongbox.TAB_LABEL_SEARCH, func(r core.Result) bool {
		return r.NS == strongbox.NS_CATALOGUE_ADDON
	})
	gui_search_tab := gui.GetTab(strongbox.TAB_LABEL_SEARCH)
	gui_search_tab.IgnoreMissingParents = true
	gui_search_tab.SetColumnAttrs(search_columns())
	gui_search_tab.SetSearchFilter(strongbox.CatalogueSearchFilter)

	// --- files tab

	// filesystem results browsed via the `fs-browse` service, plus the terminal
	// rows shown when loading a directory's children was abandoned
	gui.AddTab("files", func(r core.Result) bool {
		return r.NS == bw.BW_NS_FS_DIR || r.NS == bw.BW_NS_FS_FILE || r.NS == core.NS_LOAD_FAILURE
	})
	gui.GetTab("files").SetColumnAttrs(files_columns())

	// the files tab starts with the user's home directory as a browsable root
	app.AddReplaceResults(bw.MakeDirResult(core.HomePath("")))

	// --- log tab

	gui.AddLogTab("log")

	gui.ApplyTablelistStyling()
	gui.Show()

	// --- init providers

	app.RegisterProvider(bw.Provider(app))
	sp := strongbox.Provider(app)
	app.RegisterProvider(sp)
	app.StartProviders()

	if !app.ProviderStarted(sp) {
		panic("failed to start strongbox")
	}

	// --- apply user column preferences

	addons_dir_tab.ApplyLayout(installed_layout(strongbox.FindSettings(app).Preferences))
	addons_dir_tab.OfferColumns(installed_presets(), func(layout ui.TableLayout) { save_installed_layout(app, layout) })

	gui_search_tab.ApplyLayout(search_layout(strongbox.FindSettings(app).Preferences))
	gui_search_tab.OfferColumns([]ui.ColumnPreset{{Name: "Default", Columns: strongbox.SEARCH_COL_LIST}}, func(layout ui.TableLayout) {
		strongbox.SetSearchColumns(app, layout.Columns, sort_preferences(layout.Sort))
	})

	gui.RebuildMenu()
	gui.AddTabParts()

	return gui
}

func main() {
	opts := handle_flags()
	if err := strongbox.RefuseRoot(os.Geteuid()); err != nil {
		stderr(err.Error())
		os.Exit(1)
	}
	log_file := ""
	if opts.debug {
		data_dir := strongbox.GeneratePathMap(os.Getenv, core.HomePath(""))["app.data-dir"]
		logger, path, err := with_log_file(slog.Default(), data_dir)
		if err != nil {
			slog.Error("not writing a log file", "error", err)
		}
		slog.SetDefault(logger)
		log_file = path
	}
	gui := main_gui(gui_opts{log_file: log_file})
	gui.WG.Wait()
	gui.App().Stop()
}
