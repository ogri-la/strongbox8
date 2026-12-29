package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// an addon to update from "1.0" to "2.0" in a batch.
type batch_addon struct {
	Label   string   // "Alpha"
	Repo    string   // "a/alpha"
	DirList []string // the directories in the new zip. defaults to the label
	Broken  bool     // the zip cannot be downloaded
}

func (ba batch_addon) zip_url() string {
	return "https://github.com/" + ba.Repo + "/releases/download/2.0/EveryAddon-2.0-retail.zip"
}

// returns an app with each of `ba_list` installed at "1.0" and checked for updates.
func batch_app(t *testing.T, ba_list ...batch_addon) (*core.App, string, *http_utils.FixtureTransport) {
	t.Helper()
	routes := map[string]http_utils.Fixture{}
	spec_list := []test_addon_spec{}
	for _, ba := range ba_list {
		dir_list := ba.DirList
		if dir_list == nil {
			dir_list = []string{ba.Label}
		}
		zip_bytes, _ := os.ReadFile(zip_of(t, test_addon_spec{DirList: dir_list, Version: "2.0"}))
		releases := strings.ReplaceAll(github_releases_json("2.0", "retail"), "github.com/a/b/", "github.com/"+ba.Repo+"/")
		routes[github_release_list_url(ba.Repo)] = http_utils.Fixture{Body: []byte(releases)}
		routes[ba.zip_url()] = http_utils.Fixture{Body: zip_bytes}
		if ba.Broken {
			routes[ba.zip_url()] = http_utils.Fixture{Status: 404}
		}
		spec_list = append(spec_list, test_addon_spec{DirList: []string{ba.Label}, Source: SOURCE_GITHUB, SourceID: ba.Repo, Version: "1.0"})
	}
	app, path, ft := app_with_installed(t, routes, spec_list...)
	CheckForUpdates(app)
	return app, path, ft
}

// calls `on_request` with the URL of each request before it is answered.
type hook_transport struct {
	next       http.RoundTripper
	on_request func(url string)
}

func (ht hook_transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ht.on_request(req.URL.String())
	return ht.next.RoundTrip(req)
}

// returns the versions of the addons in the addons dir at `path`, by directory.
func installed_versions(t *testing.T, path string) map[string]string {
	t.Helper()
	out := map[string]string{}
	addon_list, err := LoadAllInstalledAddons(MakeAddonsDir(path))
	assert.NoError(t, err)
	for _, a := range addon_list {
		out[a.DirName] = a.InstalledVersion
	}
	return out
}

func all_ids(app *core.App) []string {
	id_list := []string{}
	for _, r := range addon_results(app) {
		id_list = append(id_list, r.ID)
	}
	return id_list
}

// returns the names of the addons `log` says were installed, in order.
func installed_order(log string) []string {
	out := []string{}
	for line := range strings.Lines(log) {
		if strings.Contains(line, `msg="installed addon"`) {
			_, after, _ := strings.Cut(line, " addon=")
			label, _, _ := strings.Cut(after, " ")
			out = append(out, label)
		}
	}
	return out
}

// every download is under way before any finishes, no install starts until all have, and
// installs run in name order whatever order downloads finish in.
func Test_UpdateAddons__downloads_together_installs_in_order(t *testing.T) {
	app, path, ft := batch_app(t, batch_addon{Label: "Charlie", Repo: "a/c"}, batch_addon{Label: "Alpha", Repo: "a/a"}, batch_addon{Label: "Bravo", Repo: "a/b"})
	var started sync.WaitGroup
	started.Add(3)
	all_started := make(chan bool)
	go func() { started.Wait(); close(all_started) }()
	app.HTTPClient.Transport = hook_transport{next: ft, on_request: func(url string) {
		started.Done()
		select {
		case <-all_started:
		case <-time.After(5 * time.Second):
			t.Error("downloads did not run together")
		}
		if strings.Contains(url, "/a/a/") {
			time.Sleep(50 * time.Millisecond) // Alpha's download finishes last
			assert.Equal(t, map[string]string{"Alpha": "1.0", "Bravo": "1.0", "Charlie": "1.0"}, installed_versions(t, path))
		}
	}}

	log := capture_log(func() { assert.NoError(t, UpdateAddons(app, all_ids(app))) })
	assert.Equal(t, []string{"Alpha", "Bravo", "Charlie"}, installed_order(log))
	assert.Equal(t, map[string]string{"Alpha": "2.0", "Bravo": "2.0", "Charlie": "2.0"}, installed_versions(t, path))
	for _, r := range addon_results(app) {
		assert.False(t, r.Tags.Contains(core.TAG_BUSY), r.ID)
	}
	assert.Empty(t, app.Jobs())
}

func Test_UpdateAddons__one_download_fails(t *testing.T) {
	app, path, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a"}, batch_addon{Label: "Bravo", Repo: "a/b", Broken: true}, batch_addon{Label: "Charlie", Repo: "a/c"})
	err := UpdateAddons(app, all_ids(app))
	assert.ErrorContains(t, err, "Bravo")
	assert.NotContains(t, err.Error(), "Alpha")
	assert.Equal(t, map[string]string{"Alpha": "2.0", "Bravo": "1.0", "Charlie": "2.0"}, installed_versions(t, path))
	for _, r := range addon_results(app) {
		assert.False(t, r.Tags.Contains(core.TAG_BUSY), r.ID)
	}
}

// an addon uninstalled by an earlier install in the batch is not brought back.
func Test_UpdateAddons__replaced_by_earlier_install(t *testing.T) {
	app, path, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a", DirList: []string{"Alpha", "Bravo"}}, batch_addon{Label: "Bravo", Repo: "a/b"})
	assert.NoError(t, UpdateAddons(app, all_ids(app)))
	assert.Len(t, addon_results(app), 1)
	assert.NoFileExists(t, filepath.Join(path, "bravo--2-0.zip"))
	assert.FileExists(t, filepath.Join(path, "alpha--2-0.zip"))
	nfo := read_nfo(t, MakeAddonsDir(path), "Bravo")
	assert.False(t, nfo.IsMutualDependency())
	top, _ := nfo.Top()
	assert.Equal(t, "a/a", string(top.SourceID))
}

// two addons whose downloads are saved under the same name are each installed from their own.
func Test_UpdateAddons__same_name(t *testing.T) {
	for _, keep := range []*int{nil, new(0)} {
		app, path, ft := batch_app(t, batch_addon{Label: "One", Repo: "a/one"}, batch_addon{Label: "Two", Repo: "a/two"})
		apply_settings(app, func(s Settings) Settings { s.Preferences.AddonZipsToKeep = keep; return s })
		id_list := all_ids(app)
		for _, id := range id_list {
			app.UpdateResult(id, func(r core.Result) core.Result {
				a := r.Item.(Addon)
				a.CatalogueAddon = &CatalogueAddon{Name: "everyaddon", Label: "EveryAddon", Source: SOURCE_GITHUB, SourceID: FlexString(a.SourceID)}
				a.NFO.Name = "everyaddon"
				r.Item = MakeAddon(*a.AddonsDir, a.InstalledAddonGroup, a.Primary, a.NFO, a.CatalogueAddon, a.SourceUpdateList)
				return r
			}).Wait()
			assert.Equal(t, "everyaddon", app.GetResult(id).Item.(Addon).Name)
		}
		assert.NoError(t, UpdateAddons(app, id_list))
		assert.Equal(t, map[string]string{"One": "2.0", "Two": "2.0"}, installed_versions(t, path))
		assert.Empty(t, ft.Unrouted())
	}
}

// an addon ignored while the downloads run is left alone.
func Test_UpdateAddons__ignored_while_downloading(t *testing.T) {
	app, path, ft := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a"})
	id := all_ids(app)[0]
	app.HTTPClient.Transport = hook_transport{next: ft, on_request: func(string) {
		assert.NoError(t, IgnoreAddons(app, []*core.Result{app.GetResult(id)}))
	}}
	assert.NoError(t, UpdateAddons(app, []string{id}))
	assert.Equal(t, map[string]string{"Alpha": "1.0"}, installed_versions(t, path))
	assert.NoFileExists(t, filepath.Join(path, "alpha--2-0.zip"))
	assert.False(t, addon_results(app)[0].Tags.Contains(core.TAG_BUSY))
}

func Test_ReinstallAddons__several(t *testing.T) {
	app, path, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a"}, batch_addon{Label: "Bravo", Repo: "a/b"})
	assert.NoError(t, UpdateAddons(app, all_ids(app)))
	for _, dir := range []string{"Alpha", "Bravo"} {
		assert.NoError(t, os.Remove(filepath.Join(path, dir, dir+".lua")))
	}
	assert.NoError(t, ReinstallAddons(app, all_ids(app)))
	for _, dir := range []string{"Alpha", "Bravo"} {
		assert.FileExists(t, filepath.Join(path, dir, dir+".lua"))
	}
}

func Test_ReloadAddonsDir__busy_kept(t *testing.T) {
	app, path, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a"}, batch_addon{Label: "Bravo", Repo: "a/b"})
	given := all_ids(app)[0]
	set_busy(app, given, true)
	assert.NoError(t, ReloadAddonsDir(app, MakeAddonsDir(path)))
	for _, r := range addon_results(app) {
		assert.Equal(t, r.ID == given, r.Tags.Contains(core.TAG_BUSY), r.ID)
	}
}

// each job expects every addon, including one that fails and one that is skipped.
func Test_UpdateAddons__progress(t *testing.T) {
	app, _, _ := batch_app(t,
		batch_addon{Label: "Alpha", Repo: "a/a", DirList: []string{"Alpha", "Bravo"}},
		batch_addon{Label: "Bravo", Repo: "a/b"},
		batch_addon{Label: "Charlie", Repo: "a/c", Broken: true})
	actual := map[string]int{} // job name => steps expected
	var mu sync.Mutex
	sample := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, info := range app.Jobs() {
			if info.ItemID == "" {
				actual[info.Name] = info.Total
			}
		}
	}
	// observers are read by the goroutine applying updates, so it adds this one
	app.UpdateState(func(s core.State) core.State {
		app.AddObserver(job_observer{sample})
		return s
	}).Wait()
	UpdateAddons(app, all_ids(app))
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 3, actual["downloading"])
	assert.Equal(t, 3, actual["updating"])
	assert.Empty(t, app.Jobs())
}

// each addon has its own job from the start, which shows its download and goes once the addon is
// installed, or cannot be.
func Test_UpdateAddons__progress_of_each(t *testing.T) {
	app, _, _ := batch_app(t,
		batch_addon{Label: "Alpha", Repo: "a/a", DirList: []string{"Alpha", "Bravo"}},
		batch_addon{Label: "Bravo", Repo: "a/b"},
		batch_addon{Label: "Charlie", Repo: "a/c", Broken: true},
		batch_addon{Label: "Delta", Repo: "a/d"})
	type progress struct{ num, full int }
	history := []progress{} // the number of addons with a job, and those fully downloaded, as they change
	var mu sync.Mutex
	app.UpdateState(func(s core.State) core.State {
		app.AddObserver(job_observer{func() {
			mu.Lock()
			defer mu.Unlock()
			now := progress{}
			for _, info := range app.Jobs() {
				if info.ItemID != "" {
					now.num++
					if info.Percent() == 100 {
						now.full++
					}
				}
			}
			history = append(history, now)
		}})
		return s
	}).Wait()
	assert.Error(t, UpdateAddons(app, all_ids(app)))
	app.Flush()
	mu.Lock()
	defer mu.Unlock()
	most := progress{}
	for _, now := range history {
		most = progress{max(most.num, now.num), max(most.full, now.full)}
	}
	assert.Equal(t, progress{4, 3}, most)
	assert.Empty(t, app.Jobs())
}

// a row stays busy until its own addon is installed.
func Test_UpdateAddons__rows_busy_until_installed(t *testing.T) {
	app, _, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a"}, batch_addon{Label: "Bravo", Repo: "a/b"})
	between := 0 // times the state had only Alpha installed
	app.UpdateState(func(s core.State) core.State {
		app.AddObserver(results_observer{func() {
			idx := map[string]core.Result{}
			for _, r := range app.GetResultList() {
				if a, is_addon := r.Item.(Addon); is_addon {
					idx[a.Label] = r
				}
			}
			alpha, bravo := idx["Alpha"], idx["Bravo"]
			if alpha.Item == nil || bravo.Item == nil {
				return
			}
			if alpha.Item.(Addon).InstalledVersion == "2.0" && bravo.Item.(Addon).InstalledVersion == "1.0" {
				between++
				assert.True(t, bravo.Tags.Contains(core.TAG_BUSY))
			}
		}})
		return s
	}).Wait()
	assert.NoError(t, UpdateAddons(app, all_ids(app)))
	app.UpdateState(func(s core.State) core.State {
		assert.NotZero(t, between)
		return s
	}).Wait()
}

type results_observer struct{ on_results func() }

func (ro results_observer) OnResultsChanged(_, _ *core.Snapshot) { ro.on_results() }
func (ro results_observer) OnAction(core.Action)                 {}

type job_observer struct{ on_jobs func() }

func (jo job_observer) OnResultsChanged(_, _ *core.Snapshot) {}
func (jo job_observer) OnAction(core.Action)                 { jo.on_jobs() }
