package main

import (
	"bw/bw"
	"bw/core"
	"bw/http_utils"
	"bw/ui"
	"flag"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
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

// returns the logging level chosen in the command line arguments `args`, INFO by default.
// returns an error for an unknown flag or level.
func parse_logging_level(args []string) (slog.Level, error) {
	fs := flag.NewFlagSet("strongbox", flag.ContinueOnError)
	verbosity := fs.String("verbosity", "info", "level is one of 'debug', 'info', 'warn', 'error'")
	if err := fs.Parse(args); err != nil {
		return slog.LevelInfo, err
	}
	level, present := LOGGING_LEVEL_MAP[*verbosity]
	if !present {
		return slog.LevelInfo, fmt.Errorf("unknown verbosity level: %s", *verbosity)
	}
	return level, nil
}

// reads the command line flags and sets the default logger's level.
// exits with a status of 1 when the flags cannot be read.
func handle_flags() {
	logging_level, err := parse_logging_level(os.Args[1:])
	if err != nil {
		stderr(err.Error())
		os.Exit(1)
	}
	slog.SetDefault(slog.New(tint.NewHandler(os.Stderr, &tint.Options{Level: logging_level})))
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

// the installed tab's column declarations, by column key. a key not present is a fit
// column with no maximum width.
// the description is the stretch column: its values are prose, so it gives up width first.
var installed_column_attrs = map[string]ui.UIColumn{
	core.ITEM_FIELD_NAME: {MaxWidth: name_max_width},
	core.ITEM_FIELD_DESC: {Stretch: true, MinWidth: 20, MaxWidth: desc_max_width},
	"tags":               {MaxWidth: tags_max_width},
	"installed-version":  {MaxWidth: version_max_width},
	"available-version":  {MaxWidth: version_max_width},
	"combined-version":   {MaxWidth: combined_max_width},
}

// returns the installed tab's columns, showing those named in `selected_columns`.
func installed_columns(selected_columns []string) []ui.UIColumn {
	shown := strongbox.SelectedColumnKeys(selected_columns)
	column_list := []ui.UIColumn{}
	for _, key := range strongbox.InstalledColumnKeys() {
		col := installed_column_attrs[key]
		col.Title = key
		col.Hidden = !shown.Contains(key)
		column_list = append(column_list, col)
	}
	return column_list
}

// returns the search tab's columns. the description is the stretch column.
func search_columns() []ui.UIColumn {
	return []ui.UIColumn{
		{Title: "source", Hidden: true},
		{Title: core.ITEM_FIELD_NAME, MaxWidth: name_max_width},
		{Title: core.ITEM_FIELD_DESC, Stretch: true, MinWidth: 30, MaxWidth: desc_max_width},
		{Title: "tags", MaxWidth: tags_max_width},
		{Title: core.ITEM_FIELD_DATE_UPDATED, Hidden: true},
		{Title: "downloads"},
		{Title: "installed"},
	}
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
}

// builds the whole application: starts boardwalk, builds the GUI and its tabs, registers
// the providers and applies the user's column preferences.
// returns the GUI without waiting on it, so tests can drive it.
// panics if the strongbox provider fails to start.
func main_gui(opts gui_opts) *ui.GUIUI {
	tk.SetDebugHandle(func(script string) {
		slog.Debug("tk", "script", script)
	})
	tk.SetErrorHandle(func(err error) {
		slog.Error("tk", "error", err)
		debug.PrintStack()
	})

	app := core.Start() // start boardwalk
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

	gui.Start().Wait() // installs tcl/tk scripts, starts boardwalk gui

	// --- init Strongbox

	gui.AddTab(strongbox.TAB_LABEL_INSTALLED, func(r core.Result) bool {
		if r.ParentID == "" {
			return r.NS == strongbox.NS_ADDONS_DIR
		}
		return true
	})
	addons_dir_tab := gui.GetCurrentTab()

	addons_dir_tab.SetColumnAttrs(installed_columns(strongbox.COL_LIST_DEFAULT))

	// --- search catalogue tab

	gui.AddTab("search", func(r core.Result) bool {
		return r.NS == strongbox.NS_CATALOGUE_ADDON
	})
	gui_search_tab := gui.GetTab("search")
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

	addons_dir_tab.SetColumnAttrs(installed_columns(strongbox.FindSettings(app).Preferences.SelectedColumns))

	gui.RebuildMenu()

	return gui
}

func main() {
	handle_flags()
	if err := strongbox.RefuseRoot(os.Geteuid()); err != nil {
		stderr(err.Error())
		os.Exit(1)
	}
	gui := main_gui(gui_opts{})
	gui.WG.Wait()
	gui.App().Stop()
}
