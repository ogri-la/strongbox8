package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	mapset "github.com/deckarep/golang-set/v3"
)

// updating, re-installing and installing specific releases of installed addons.
// clj: `cli.clj/update-selected`, `update-all`, `re-install-or-update`, `set-version`

// set while an update all is running, so another is refused rather than queued.
func update_all_running(app *core.App) *atomic.Bool { return app_flag(app, "update-all-running") }

// returns `a` ready to install: strongbox-installed addons keep their group ID, an addon
// strongbox did not install takes its catalogue URL, or its directory name, as one.
func install_target(a Addon) Addon {
	if a.NFO != nil && a.NFO.GroupID != "" {
		return a
	}
	group_id := a.URL
	if group_id == "" {
		group_id = "dir:" + a.DirName
	}
	nfo := NFO{GroupID: group_id, Ignored: a.Ignored}
	installed := MakeAddon(*a.AddonsDir, a.InstalledAddonGroup, a.Primary, &nfo, a.CatalogueAddon, a.SourceUpdateList)
	installed.SourceUpdate = a.SourceUpdate
	return installed
}

// returns the releases of `a` offered for its addons dir's game track and strictness,
// newest first.
func addon_releases(a Addon) []SourceUpdate {
	if a.AddonsDir == nil {
		return []SourceUpdate{}
	}
	return _make_addon__filter_source_updates(a.SourceUpdateList, a.AddonsDir.GameTrackID, a.AddonsDir.Strict)
}

// gives the addon in the result `id` the catalogue match and updates of `a`, the addon it
// was before installing. does nothing when there is no such result.
func keep_match(app *core.App, id string, a Addon) {
	if !app.HasResult(id) {
		return
	}
	app.UpdateResult(id, func(r core.Result) core.Result {
		current := r.Item.(Addon)
		r.Item = MakeAddon(*current.AddonsDir, current.InstalledAddonGroup, current.Primary, current.NFO, a.CatalogueAddon, a.SourceUpdateList)
		return tag_addon_result(r)
	}).Wait()
	mark_installed_in_state(app)
}

// a release chosen for an installed addon.
type release_install struct {
	ID      string // the addon's result ID
	Addon   Addon  // as it was when the release was chosen
	Release SourceUpdate
	Warning string // what to warn the user about once it is installed, or ""
}

// returns the addon to install, with the release chosen for it.
func (ri release_install) target() Addon {
	target := install_target(ri.Addon)
	target.SourceUpdate = &ri.Release
	return target
}

// installs `zipfile`, downloaded for `ri`, and reloads the addons dir. messages about the addon
// are counted from now on.
// an addon strongbox did not install changes result ID once installed, see
// `addon_result_id`: its catalogue match and updates move to the new ID.
func install_release(app *core.App, ri release_install, zipfile PathToFile) error {
	addons_dir, target := *ri.Addon.AddonsDir, ri.target()
	app.RestartLogCounts(ri.ID)
	err := install_downloaded(app, addons_dir, target, zipfile, InstallOpts{})
	// also after a failure: what is wrong with the addon as it is now is logged again
	if rerr := ReloadAddonsDir(app, addons_dir); rerr != nil {
		slog.Warn("failed to reload addons directory", core.About(addons_dir.Path), "addons-dir", addons_dir.Path, "error", rerr)
		return err
	}
	if err != nil {
		return err
	}
	if new_id := addon_result_id(addons_dir.Path, target); new_id != ri.ID {
		keep_match(app, new_id, ri.Addon)
	}
	return nil
}

// returns the addon in the result `id`, or an error when there is none.
func addon_by_id(app *core.App, id string) (Addon, error) {
	r := app.GetResult(id)
	if r == nil {
		return Addon{}, fmt.Errorf("addon is gone: %s", id)
	}
	a, ok := r.Item.(Addon)
	if !ok || a.AddonsDir == nil {
		return Addon{}, fmt.Errorf("not an installed addon: %s", id)
	}
	return a, nil
}

// returns a function showing the progress of a download as that of `job`.
func report_progress(job *core.Job) http_utils.ProgressFn {
	return func(done int64, total int64) { job.SetProgress(int(done), int(total)) }
}

// how many addons are downloaded at once.
const DOWNLOAD_CONCURRENCY = 4

// orders installs by addon name, then by result ID, which holds the group ID.
// the order decides which addon wins a directory they share, so it is always the same.
func compare_release_install(a, b release_install) int {
	return cmp.Or(strings.Compare(a.target().Name, b.target().Name), strings.Compare(a.ID, b.ID))
}

// installs each of `ri_list` as the job `job_name`: their zips are downloaded together, then
// installed one at a time in the order of `compare_release_install`.
// an addon `wanted` no longer accepts when its turn comes, or that is gone, is skipped: an
// earlier install may have replaced it, or the user changed it while it was downloaded.
// a failure is reported and the rest are still installed. returns the failures joined.
func install_releases(app *core.App, job_name string, ri_list []release_install, wanted func(Addon) bool) error {
	type download struct {
		zipfile PathToFile
		err     error
	}
	job_idx := map[string]*core.Job{} // result ID => the job showing the progress of its addon
	fetch := func(ri release_install) download {
		zipfile, err := download_checked(app, *ri.Addon.AddonsDir, ri.target(), report_progress(job_idx[ri.ID]))
		return download{zipfile, err}
	}

	ri_list = slices.SortedFunc(slices.Values(ri_list), compare_release_install)
	for _, ri := range ri_list {
		set_busy(app, ri.ID, true)
		job := app.StartItemJob(ri.ID, job_name)
		defer job.Finish()
		job_idx[ri.ID] = job
	}

	// zips are named, and pruned after an install, by addon name. a second addon with the same
	// name is downloaded when its turn comes, so neither replaces nor deletes the other's zip.
	seen := mapset.NewSet[string]()
	download_list := []release_install{}
	for _, ri := range ri_list {
		if seen.Add(slugify(ri.target().Name)) {
			download_list = append(download_list, ri)
		}
	}

	downloading := app.StartJob("downloading", len(download_list))
	defer downloading.Finish()
	result_list := map_concurrently(DOWNLOAD_CONCURRENCY, download_list, func(ri release_install) download {
		defer downloading.Tick(1)
		return fetch(ri)
	})
	downloaded := map[string]download{} // result ID => its download
	for i, ri := range download_list {
		downloaded[ri.ID] = result_list[i]
	}

	installing := app.StartJob(job_name, len(ri_list)) // started first, so the app is never idle in between
	defer installing.Finish()
	downloading.Finish()

	err_list := []error{}
	for _, ri := range ri_list {
		func() {
			defer installing.Tick(1)
			defer job_idx[ri.ID].Finish()
			defer set_busy(app, ri.ID, false)
			d, is_downloaded := downloaded[ri.ID]
			if current, err := addon_by_id(app, ri.ID); err != nil || !wanted(current) {
				slog.Info("addon has changed since its download started, skipping it", core.About(ri.ID), "addon", ri.Addon.Label)
				if d.zipfile != "" {
					os.Remove(d.zipfile)
				}
				return
			}
			if !is_downloaded {
				d = fetch(ri)
			}
			err := d.err
			if err == nil {
				err = install_release(app, ri, d.zipfile)
			}
			if err != nil {
				slog.Warn("failed to install release", core.About(ri.ID), "addon", ri.Addon.Label, "version", ri.Release.Version, "error", err)
				err_list = append(err_list, fmt.Errorf("%s: %w", ri.Addon.Label, err))
				return
			}
			about := core.About(addon_result_id(ri.Addon.AddonsDir.Path, ri.target()))
			slog.Info("installed addon", about, "addon", ri.Addon.Label, "version", ri.Release.Version)
			if ri.Warning != "" {
				slog.Warn(ri.Warning, about, "addon", ri.Addon.Label, "installed-version", ri.Addon.InstalledVersion, "version", ri.Release.Version)
			}
		}()
	}
	return errors.Join(err_list...)
}

// updates the addons in the results `id_list` that can be updated, see `install_releases`.
// the others are skipped. returns the failures joined.
func UpdateAddons(app *core.App, id_list []string) error {
	err_list := []error{}
	ri_list := []release_install{}
	for _, id := range id_list {
		a, err := addon_by_id(app, id)
		if err != nil {
			err_list = append(err_list, err)
			continue
		}
		if Updateable(a) {
			ri_list = append(ri_list, release_install{ID: id, Addon: a, Release: *a.SourceUpdate})
		}
	}
	return errors.Join(append(err_list, install_releases(app, "updating", ri_list, Updateable))...)
}

var ErrUpdatesInProgress = errors.New("updates in progress, 'update all' ignored")

// updates every updateable addon in the selected addons dir.
// refused while another update all is running.
// clj: `cli.clj/update-all`
func UpdateAll(app *core.App) error {
	if !update_all_running(app).CompareAndSwap(false, true) {
		return ErrUpdatesInProgress
	}
	defer update_all_running(app).Store(false)
	addons_dir, err := selected_addon_dir(app)
	if err != nil {
		return err
	}
	id_list := []string{}
	for _, r := range updateable_addons(app, addons_dir) {
		id_list = append(id_list, r.ID)
	}
	return UpdateAddons(app, id_list)
}

// returns `true` when `a` can be re-installed: it is installed, not ignored, and has a
// source to install from.
// clj: `addon.clj/re-installable?`
func re_installable(a Addon) bool {
	return len(a.InstalledAddonGroup) > 0 && !a.IsIgnored && a.Source != "" && a.SourceID != ""
}

// returns the release to re-install `a` from: the one at its installed version when the
// host still offers it, else its chosen update, and whether the installed version was
// found.
// clj: `cli.clj/-find-replace-release`
func reinstall_release(a Addon) (SourceUpdate, bool, bool) {
	for _, su := range addon_releases(a) {
		if su.Version == a.InstalledVersion {
			return su, true, true
		}
	}
	if a.SourceUpdate != nil {
		return *a.SourceUpdate, false, true
	}
	return SourceUpdate{}, false, false
}

// re-installs the addons in the results `id_list`, each at its installed version when
// the host still offers it, see `install_releases`. addons that cannot be re-installed are
// skipped. returns the failures joined.
func ReinstallAddons(app *core.App, id_list []string) error {
	err_list := []error{}
	ri_list := []release_install{}
	for _, id := range id_list {
		a, err := addon_by_id(app, id)
		if err != nil || !re_installable(a) {
			continue
		}
		release, same_version, ok := reinstall_release(a)
		if !ok {
			err_list = append(err_list, fmt.Errorf("%s: no release to re-install", a.Label))
			continue
		}
		warning := ""
		if !same_version {
			warning = "installed version is no longer available, the latest was installed instead"
		}
		ri_list = append(ri_list, release_install{ID: id, Addon: a, Release: release, Warning: warning})
	}
	return errors.Join(append(err_list, install_releases(app, "re-installing", ri_list, re_installable))...)
}

// installs the release `version` of the addon in the result `id`.
// refused for pinned and ignored addons, and when the release is not offered for the
// addons dir's game track and strictness.
// clj: `cli.clj/set-version`
func InstallAddonRelease(app *core.App, id string, version string) error {
	a, err := addon_by_id(app, id)
	if err != nil {
		return err
	}
	if a.IsIgnored || a.IsPinned {
		return fmt.Errorf("%s is ignored or pinned, its release cannot be changed", a.Label)
	}
	for _, su := range addon_releases(a) {
		if su.Version == version {
			ri := release_install{ID: id, Addon: a, Release: su}
			set_busy(app, id, true)
			defer set_busy(app, id, false)
			installing := app.StartJob("installing", 0)
			defer installing.Finish()
			job := app.StartItemJob(id, "installing")
			defer job.Finish()
			zipfile, err := download_checked(app, *a.AddonsDir, ri.target(), report_progress(job))
			if err != nil {
				return err
			}
			return install_release(app, ri, zipfile)
		}
	}
	return fmt.Errorf("%s has no release %s for this addons directory", a.Label, version)
}
