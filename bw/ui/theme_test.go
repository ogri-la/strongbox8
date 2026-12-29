package ui

import (
	"bw/core"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

var hex_colour = regexp.MustCompile(`#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b`)

func Test_theme_list(t *testing.T) {
	expected := slices.Sorted(maps.Keys(theme_light.colours))
	for _, theme := range theme_list {
		assert.Equal(t, expected, slices.Sorted(maps.Keys(theme.colours)), theme.Name)
		for name, colour := range theme.colours {
			assert.Regexp(t, `^#[0-9a-f]{6}$`, colour, "%s: %s", theme.Name, name)
		}
		actual, known := find_theme(theme.Name)
		assert.True(t, known)
		assert.Equal(t, theme.Label, actual.Label)
	}
	actual, known := find_theme("purple")
	assert.False(t, known)
	assert.Equal(t, "light", actual.Name)
}

// every colour asked for in Tcl is in the themes.
func Test_theme_list__tcl(t *testing.T) {
	asked := regexp.MustCompile(`colour\(([a-z-]+)\)`)
	num := 0
	for _, path := range []string{"theme.tcl", "tooltip.tcl", "progress.tcl"} {
		b, err := os.ReadFile(filepath.Join("tcl-tk", "bw-widgets", path))
		assert.NoError(t, err)
		for _, match := range asked.FindAllStringSubmatch(string(b), -1) {
			assert.Contains(t, theme_light.colours, colour_name(match[1]), path)
			num++
		}
	}
	assert.Greater(t, num, 30)
}

// colours are written in `theme.go` and nowhere else, but for Tk's light theme and the theme editor.
func Test_colours_are_in_themes(t *testing.T) {
	assert.NoError(t, filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && slices.Contains([]string{"tablelist7.6", "ttk-themes", "tests"}, entry.Name()) {
			return filepath.SkipDir
		}
		is_code := strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".tcl")
		if entry.IsDir() || !is_code || path == "theme.go" || strings.Contains(path, "theme-editor") {
			return nil
		}
		b, err := os.ReadFile(path)
		for i, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && !strings.Contains(line, "//") {
				assert.NotRegexp(t, hex_colour, line, "%s:%d", path, i+1)
			}
		}
		return err
	}))
}

// returns the contrast of the colours `a` and `b`, from 1 to 21, as WCAG 2 has it.
func contrast(a string, b string) float64 {
	luminance := func(colour string) float64 {
		part := func(at int) float64 {
			n, _ := strconv.ParseInt(colour[at:at+2], 16, 0)
			c := float64(n) / 255
			if c <= 0.04045 {
				return c / 12.92
			}
			return math.Pow((c+0.055)/1.055, 2.4)
		}
		return 0.2126*part(1) + 0.7152*part(3) + 0.0722*part(5)
	}
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func Test_theme_contrast(t *testing.T) {
	assert.InDelta(t, 21, contrast("#000000", "#ffffff"), 0.001)
	assert.InDelta(t, 1, contrast("#6272a4", "#6272a4"), 0.001)

	rows := []colour_name{colour_table, colour_table_stripe}
	cases := []struct {
		least   float64
		text    colour_name
		against []colour_name
	}{
		{4.5, colour_text, []colour_name{colour_window, colour_field, colour_raised, colour_hover}},
		{4.5, colour_link, append([]colour_name{colour_window}, rows...)},
		{4.5, colour_select_text, []colour_name{colour_select}},
		{4.5, colour_table_text, append([]colour_name{colour_table_select, colour_table_heading, colour_row_updated}, rows...)},
		{4.5, colour_row_busy, append([]colour_name{colour_row_updated}, rows...)}, // an addon being updated
		{4.5, colour_row_warning, rows},
		{4.5, colour_row_error, rows},
		{4.5, colour_menu_text, []colour_name{colour_menu}},
		{4.5, colour_menu_active_text, []colour_name{colour_menu_active}},
		{4.5, colour_tooltip_text, []colour_name{colour_tooltip}},
		{3, colour_disabled, []colour_name{colour_window}},
		{3, colour_menu_disabled, []colour_name{colour_menu}},
		{3, colour_row_muted, rows},
		{3, colour_progress, []colour_name{colour_table}},
	}
	for _, theme := range theme_list {
		for _, c := range cases {
			for _, background := range c.against {
				actual := contrast(theme.colours[c.text], theme.colours[background])
				assert.GreaterOrEqual(t, actual, c.least, "%s: %s on %s", theme.Name, c.text, background)
			}
		}
	}
}

// part of `Test_gui_live`, see there.
func check_themes(t *testing.T, gui *GUIUI) {
	app := gui.App()
	ns := core.MakeNS("test", "themes", "item")
	gui.AddTab("themes", func(r core.Result) bool { return r.NS == ns })
	tab := gui.GetTab("themes")
	tab.SetColumnAttrs([]UIColumn{{Title: core.ITEM_FIELD_NAME}, {Title: core.COLUMN_STATUS}})
	tagged := func(id string, tags ...core.Tag) core.Result {
		r := core.MakeResult(ns, named_item{"https://example.org/" + id}, "theme:"+id)
		r.Tags.Append(tags...)
		return r
	}
	app.AddReplaceResults(tagged("plain"), tagged("busy", core.TAG_BUSY, core.TAG_HAS_UPDATE), tagged("muted", core.TAG_MUTED)).Wait()
	gui.SetActiveTab("themes")
	gui.RebuildMenu()
	job := app.StartItemJob("theme:busy", "updating")
	job.SetProgress(40, 100)
	assert.Eventually(t, gui.jobs_caught_up, time.Second, 5*time.Millisecond)
	told := []string{}
	gui.OnThemeChange = func(name string) { told = append(told, name) }
	defer func() { gui.OnThemeChange = nil }()

	eval := func(format string, args ...any) (out string) {
		var err error
		gui.TkSync(func() { out, err = tk.MainInterp().UnsafeEvalAsString(fmt.Sprintf(format, args...)) })
		assert.NoError(t, err)
		return out
	}
	table := tab.table_widj.Tablelist.Id()
	gui.TkSync(func() {
		tab.table_widj.SelectionSet(tab.ItemFkeyIndex["theme:muted"])
		tab.OpenProperties("theme:plain")
	})
	assert.True(t, gui.ChooseMenuItem("Help", "About"))

	// checks that everything open has the colours of `theme`
	check := func(theme Theme) {
		colour := func(name colour_name) string { return theme.colours[name] }
		assert.Equal(t, theme.tk_theme, eval("ttk::style theme use"))
		assert.Equal(t, colour(colour_window), eval("ttk::style lookup TLabel -background"))
		assert.Equal(t, colour(colour_table), eval("%s cget -background", table))
		assert.Equal(t, colour(colour_table_stripe), eval("%s cget -stripebackground", table))
		assert.Equal(t, colour(colour_menu), eval("%s cget -background", gui.menus["View"].menu.Id()))
		assert.Equal(t, colour(colour_table_line), eval("%s.vsep0 cget -background", table), "a line between columns")
		assert.Equal(t, map[bool]string{true: "flat", false: "raised"}[theme.Name == "dark"], eval("[%s labelpath 0] cget -relief", table))
		assert.Equal(t, colour(colour_divider), eval("%s cget -background", tab.paned.Id()))
		assert.Equal(t, colour(colour_menu), eval("menu .theme_menu; set c [.theme_menu cget -background]; destroy .theme_menu; set c"), "one made now")
		gui.TkSync(func() {
			assert.Equal(t, colour(colour_row_busy), tab.RowOption("theme:busy", "-foreground"))
			assert.Equal(t, colour(colour_row_updated), tab.RowOption("theme:busy", "-background"))
			assert.Equal(t, colour(colour_row_muted), tab.RowOption("theme:muted", "-foreground"))
			assert.Equal(t, "", tab.RowOption("theme:plain", "-foreground"))
			assert.True(t, tab.table_widj.SelectionIncludes(tab.ItemFkeyIndex["theme:muted"]))
			assert.Equal(t, map[string]int{"theme:busy": 40}, tab.Progress())
			assert.NotNil(t, tab.properties)
			assert.NotNil(t, gui.about)
		})
		assert.Equal(t, colour(colour_table), eval("%s cget -background", tab.properties.tree.Tablelist.Id()))
		assert.Equal(t, colour(colour_link), eval("%s cellcget 0,1 -foreground", tab.properties.tree.Tablelist.Id()))
		eval("::bw::tooltip::show hello")
		if eval("winfo exists .bw_tooltip") == "1" {
			assert.Equal(t, colour(colour_tooltip), eval(".bw_tooltip.text cget -background"))
			eval("::bw::tooltip::cancel")
		}
		app.AddReplaceResults(tagged("new", core.TAG_BUSY)).Wait()
		app.Flush()
		gui.TkSync(func() { assert.Equal(t, colour(colour_row_busy), tab.RowOption("theme:new", "-foreground")) })
		app.RemoveResult("theme:new").Wait()
	}

	check(theme_light)
	for _, theme := range []Theme{theme_dark, theme_light, theme_dark} {
		assert.True(t, gui.ChooseMenuItem("View", theme.Label))
		check(theme)
		ticked := []string{}
		for _, item := range gui.MenuItems("View") {
			if strings.HasPrefix(item, "✔") && strings.HasSuffix(item, " theme") {
				ticked = append(ticked, item)
			}
		}
		assert.Equal(t, []string{"✔ " + theme.Label}, ticked)
	}
	assert.True(t, gui.ChooseMenuItem("View", "Dark theme")) // it is already
	assert.Eventually(t, gui.callbacks.idle, time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"dark", "light", "dark"}, told)

	gui.SetTheme("purple")
	check(theme_light)
	assert.Eventually(t, gui.callbacks.idle, time.Second, 5*time.Millisecond)
	assert.Len(t, told, 3, "nobody is told of a change they made")

	eval("destroy %s", gui.about.window.Id())
	gui.TkSync(func() { gui.about = nil })
	job.Finish()
	tab.CloseProperties()
	app.RemoveResults(func(r core.Result) bool { return r.NS == ns }).Wait()
}

// changing theme with 6,139 rows, a tenth of them with a colour of their own.
func Benchmark_theme(b *testing.B) {
	if os.Getenv("DISPLAY") == "" {
		b.Skip("no X display, run under xvfb-run")
	}
	app := core.Start()
	app.SetDataDir(b.TempDir())
	defer app.Stop()
	var wg sync.WaitGroup
	gui := MakeGUI(app, &wg)
	app.AddObserver(gui)
	gui.SetTheme("dark")
	gui.Start().Wait()
	defer gui.Stop()
	gui.AddTab("rows", func(core.Result) bool { return true })
	gui.GetTab("rows").SetColumnAttrs(fitting_columns())
	gui.Show()
	result_list := fitting_results("rows", 6139, "a description")
	for i := 0; i < len(result_list); i += 10 {
		result_list[i].Tags.Add(core.TAG_MUTED)
	}
	app.AddReplaceResults(result_list...).Wait()
	gui.WaitForIdle()
	for _, name := range []string{"light", "dark"} {
		b.Run("to "+name, func(b *testing.B) {
			for b.Loop() {
				gui.SetTheme(name)
				gui.TkSync(func() { tk.MainInterp().UnsafeEval("update") })
			}
		})
	}
}
