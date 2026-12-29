package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

// counting addons, for the status bar and the statistics.
// clj: `core.clj/app-stats`

// asked without using up any of the limit it tells of.
const GITHUB_RATE_LIMIT_URL = "https://api.github.com/rate_limit"

// whether a GitHub token is in use, see `RegisterGithubToken`. never the token.
const KV_GITHUB_TOKEN_SET = "strongbox.github-token-set"

type catalogue_stats struct {
	Addons  int            `json:"addons"`
	Starred int            `json:"starred"`
	ByHost  map[string]int `json:"by host"`
}

type installed_stats struct {
	Addons  int            `json:"addons"`
	Matched int            `json:"matched to the catalogue"`
	Ignored int            `json:"ignored"`
	Size    string         `json:"size"`
	ByHost  map[string]int `json:"by host"` // "none" for an addon from no known host

	bytes int64
}

// GitHub's limit on requests to its API.
type github_stats struct {
	Limit     int    `json:"requests allowed"`
	Remaining int    `json:"requests left"`
	Resets    string `json:"starts again"` // "12 minutes from now"
	Token     bool   `json:"using a token"`
}

// what strongbox has, as names and values to show.
type Stats struct {
	Catalogue  catalogue_stats `json:"catalogue"`
	Installed  installed_stats `json:"installed"` // in the selected addons dir
	AddonsDirs int             `json:"addons directories"`
	GitHub     *github_stats   `json:"GitHub,omitempty"` // nil when GitHub could not be asked
}

// returns the addons, and addons dirs, in `result_list`. only those of the addons dir at
// `selected_path` count as installed.
func count_addons(result_list []core.Result, selected_path PathToDir) Stats {
	stats := Stats{Catalogue: catalogue_stats{ByHost: map[string]int{}}, Installed: installed_stats{ByHost: map[string]int{}}}
	for _, r := range result_list {
		switch item := r.Item.(type) {
		case CatalogueAddon:
			stats.Catalogue.Addons++
			stats.Catalogue.ByHost[item.Source]++
			if item.starred {
				stats.Catalogue.Starred++
			}
		case AddonsDir:
			stats.AddonsDirs++
		case Addon:
			if item.AddonsDir == nil || item.AddonsDir.Path != selected_path {
				continue
			}
			stats.Installed.Addons++
			stats.Installed.bytes += item.Size
			host := item.Source
			if host == "" {
				host = "none"
			}
			stats.Installed.ByHost[host]++
			if item.CatalogueAddon != nil {
				stats.Installed.Matched++
			}
			if item.IsIgnored {
				stats.Installed.Ignored++
			}
		}
	}
	stats.Installed.Size = http_utils.FormatSize(stats.Installed.bytes)
	return stats
}

// returns `stats` as a line of text, leaving out what there is none of:
//
//	"6,139 addons in catalogue, 23 installed addons, 5 matched, 2 addon dirs"
func status_line(stats Stats) string {
	text := ""
	add := func(count int, one string, many string) {
		if count == 0 {
			return
		}
		if text != "" {
			text += ", "
		}
		if count == 1 {
			many = one
		}
		text += core.FormatCount(int64(count)) + " " + many
	}
	add(stats.Catalogue.Addons, "addon in catalogue", "addons in catalogue")
	add(stats.Installed.Addons, "installed addon", "installed addons")
	add(stats.Installed.Matched, "matched", "matched")
	add(stats.AddonsDirs, "addon dir", "addon dirs")
	return text
}

// returns the addons in app state, counted.
func current_stats(app *core.App) Stats {
	state := app.State()
	settings, err := find_settings(state)
	if err != nil {
		return Stats{} // not loaded yet
	}
	return count_addons(state.GetResults(), settings.Preferences.SelectedAddonsDir)
}

// returns GitHub's limit from its answer `b`.
func parse_github_stats(b []byte) (github_stats, error) {
	answer := struct {
		Resources struct {
			Core *struct {
				Limit     int   `json:"limit"`
				Remaining int   `json:"remaining"`
				Reset     int64 `json:"reset"` // unix time
			} `json:"core"`
		} `json:"resources"`
	}{}
	if err := json.Unmarshal(b, &answer); err != nil {
		return github_stats{}, err
	}
	if answer.Resources.Core == nil {
		return github_stats{}, fmt.Errorf("no limit in the answer")
	}
	resets, err := core.FormatTimeHumanOffset(time.Unix(answer.Resources.Core.Reset, 0))
	if err != nil {
		return github_stats{}, err
	}
	return github_stats{Limit: answer.Resources.Core.Limit, Remaining: answer.Resources.Core.Remaining, Resets: resets}, nil
}

// asks GitHub how much of its limit is left.
// clj: `core.clj/github-stats!`
func fetch_github_stats(app *core.App) (github_stats, error) {
	headers := github_headers()
	headers["Cache-Control"] = "no-store" // an earlier answer says nothing about now
	b, err := download_ok(app, GITHUB_RATE_LIMIT_URL, "github", headers, MAX_API_BYTES)
	if err != nil {
		return github_stats{}, err
	}
	stats, err := parse_github_stats(b)
	stats.Token, _ = app.State().GetKeyAnyVal(KV_GITHUB_TOKEN_SET).(bool)
	return stats, err
}

// counts what strongbox has now, asks GitHub for its limit, and opens the result in Properties.
func ShowStats(app *core.App) {
	job := app.StartJob("counting", 0)
	defer job.Finish()
	stats := current_stats(app)
	if github, err := fetch_github_stats(app); err != nil {
		slog.Info("GitHub's request limit is not known", "error", err)
	} else {
		stats.GitHub = &github
	}
	app.AddReplaceResults(core.MakeResult(NS_STATS, stats, ID_STATS)).Wait()
	app.DispatchAction(core.Action{Type: core.ACTION_OPEN_PROPERTIES, Payload: ID_STATS})
}
