package strongbox

import (
	"bw/core"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	mapset "github.com/deckarep/golang-set/v3"
)

// checking installed addons for updates at their hosts.
// clj: `core.clj/check-for-updates`, `check-for-updates-in-parallel`

// how many addons are checked at once. requests are also limited globally, see
// `http_utils.HTTPSem`.
const UPDATE_CHECK_CONCURRENCY = 8

// returns the game tracks taken for the addons dir `ad`, most preferred first: only its own when
// it is strict.
func accepted_game_tracks(ad AddonsDir) []GameTrackID {
	if ad.Strict {
		return []GameTrackID{ad.GameTrackID}
	}
	return GAMETRACK_PREF_MAP[ad.GameTrackID]
}

// returns the most preferred of `game_tracks` the addons dir `ad` accepts, and `false` when it
// accepts none of them.
func check_game_track(ad AddonsDir, game_tracks mapset.Set[GameTrackID]) (GameTrackID, bool) {
	for _, gt := range accepted_game_tracks(ad) {
		if game_tracks.Contains(gt) {
			return gt, true
		}
	}
	return "", false
}

// returns what to tell the user when `what`, which is for `game_tracks`, is used in the addons dir
// `ad`, or "" when it is for the addons dir's game track:
//
//	"the update is for Classic and the addons directory is for Retail"
//	"the game tracks of the zip file are not known and the addons directory is for Retail"
func game_track_mismatch(what string, ad AddonsDir, game_tracks mapset.Set[GameTrackID]) string {
	if game_tracks.Contains(ad.GameTrackID) {
		return ""
	}
	wanted := GameTrackLabel(ad.GameTrackID)
	if game_tracks.IsEmpty() {
		return fmt.Sprintf("the game tracks of %s are not known and the addons directory is for %s", what, wanted)
	}
	used := sorted_game_tracks(game_tracks)
	if gt, ok := check_game_track(ad, game_tracks); ok {
		used = []GameTrackID{gt}
	}
	return fmt.Sprintf("%s is for %s and the addons directory is for %s", what, join_game_tracks(used, "%s", "and"), wanted)
}

// returns the labels of `game_tracks`, each formatted with `format`, as a phrase:
// "'Classic (TBC)', 'Classic (WotLK)' or 'Classic'"
func join_game_tracks(game_tracks []GameTrackID, format string, conjunction string) string {
	label_list := []string{}
	for _, gt := range game_tracks {
		label_list = append(label_list, fmt.Sprintf(format, GameTrackLabel(gt)))
	}
	if len(label_list) < 2 {
		return strings.Join(label_list, "")
	}
	last := len(label_list) - 1
	return strings.Join(label_list[:last], ", ") + " " + conjunction + " " + label_list[last]
}

// returns the message telling the user no release was found for the addons dir `ad` on
// `source`, naming the game tracks searched and those `sul` does have releases for:
//
//	"no 'Classic (TBC)', 'Classic (WotLK)' or 'Classic' release found on github."
//	"no 'Retail' release found on github. it has releases for 'Classic'."
//
// clj: `catalogue.clj/expand-summary`
func no_release_message(ad AddonsDir, source Source, sul []SourceUpdate) string {
	msg := fmt.Sprintf("no %s release found on %s.", join_game_tracks(accepted_game_tracks(ad), "'%s'", "or"), source)
	available := mapset.NewSet[GameTrackID]()
	for _, su := range sul {
		if su.GameTrackIDSet != nil {
			available = available.Union(su.GameTrackIDSet)
		}
	}
	if available.IsEmpty() {
		return msg
	}
	return msg + " it has releases for " + join_game_tracks(sorted_game_tracks(available), "'%s'", "and") + "."
}

// the outcome of deciding whether to check an addon.
type check_decision int

const (
	CHECK            check_decision = iota
	SKIP_IGNORED                    // the user said to leave it alone
	SKIP_NO_SOURCE                  // nothing says where it came from
	SKIP_UNSUPPORTED                // it came from a host strongbox cannot use
)

// returns whether the addon `a` should be checked for updates.
func should_check(a Addon) check_decision {
	switch {
	case a.IsIgnored:
		return SKIP_IGNORED
	case a.Source == "" || a.SourceID == "":
		return SKIP_NO_SOURCE
	case !SUPPORTED_HOSTS.Contains(a.Source):
		return SKIP_UNSUPPORTED
	}
	return CHECK
}

// sets or clears the busy mark on the result `id`, waiting for it to apply.
func set_busy(app *core.App, id string, busy bool) {
	app.UpdateResult(id, func(r core.Result) core.Result {
		if busy {
			r.Tags.Add(core.TAG_BUSY)
		} else {
			r.Tags.Remove(core.TAG_BUSY)
		}
		return r
	}).Wait()
}

// checks the addon in the result `id` for updates, marking it busy while it does.
// the addon is composed again with the updates found, from its state at the time of
// writing, never a stale copy. a failure is logged at WARN for that addon and leaves it
// as it was. returns an error when the check failed.
func check_addon(app *core.App, id string) error {
	r := app.GetResult(id)
	if r == nil {
		return fmt.Errorf("addon is gone: %s", id)
	}
	a, is_addon := r.Item.(Addon)
	if !is_addon || a.AddonsDir == nil {
		return fmt.Errorf("not an installed addon: %s", id)
	}

	switch should_check(a) {
	case SKIP_IGNORED, SKIP_NO_SOURCE:
		return nil
	case SKIP_UNSUPPORTED:
		slog.Info("addon is from an unsupported source and cannot be checked for updates", core.About(id), "addon", a.Label, "source", a.Source)
		return nil
	}

	set_busy(app, id, true)
	source_update_list, err := ExpandSummary(app, a.Source, expand_request(a))
	if err != nil {
		set_busy(app, id, false)
		slog.Warn("failed to check addon for updates", core.About(id), "addon", a.Label, "source", a.Source, "error", err)
		return err
	}

	var updated Addon
	app.UpdateResult(id, func(x core.Result) core.Result {
		current := x.Item.(Addon)
		updated = MakeAddon(*current.AddonsDir, current.InstalledAddonGroup, current.Primary, current.NFO, current.CatalogueAddon, source_update_list)
		x.Item = updated
		x.Tags.Remove(core.TAG_BUSY)
		return tag_addon_result(x)
	}).Wait()

	if updated.SourceUpdate == nil {
		slog.Info(no_release_message(*updated.AddonsDir, updated.Source, updated.SourceUpdateList), core.About(id), "addon", updated.Label)
	} else if Updateable(updated) {
		if msg := game_track_mismatch("the update", *updated.AddonsDir, updated.SourceUpdate.GameTrackIDSet); msg != "" {
			slog.Warn(msg, core.About(id), "addon", updated.Label)
		}
	}
	return nil
}

// checks the addons in the results `id_list` for updates, several at once, as a job.
// every addon is checked even when some fail. returns the errors joined.
func check_addons(app *core.App, id_list []string) error {
	job := app.StartJob("checking for updates", len(id_list))
	defer job.Finish()

	return errors.Join(map_concurrently(UPDATE_CHECK_CONCURRENCY, id_list, func(id string) error {
		defer job.Tick(1)
		return check_addon(app, id)
	})...)
}

// checks every installed addon in the selected addons dir for updates.
// an addon is checked from where it was installed, or where it was matched in the
// catalogue, so match first. blocks until every addon has been checked.
func CheckForUpdates(app *core.App) {
	addons_dir, err := selected_addon_dir(app)
	if err != nil {
		slog.Info("no addons directory selected, not checking for updates")
		return
	}
	id_list := []string{}
	for _, r := range installed_addons(app, addons_dir) {
		id_list = append(id_list, r.ID)
	}
	slog.Info("checking addons for updates", "num-addons", len(id_list))
	check_addons(app, id_list)
}

// checks the addons in `result_list` for updates, counting messages about them from now on.
// their addons dirs are reloaded first, so what is wrong with them on disk is logged again.
func CheckAddons(app *core.App, result_list []*core.Result) error {
	id_list := []string{}
	addons_dir_idx := map[PathToDir]AddonsDir{}
	for _, r := range result_list {
		id_list = append(id_list, r.ID)
		app.RestartLogCounts(r.ID)
		if a, ok := r.Item.(Addon); ok && a.AddonsDir != nil {
			addons_dir_idx[a.AddonsDir.Path] = *a.AddonsDir
		}
	}
	for path, addons_dir := range addons_dir_idx {
		if err := ReloadAddonsDir(app, addons_dir); err != nil {
			slog.Warn("failed to reload addons directory", core.About(path), "addons-dir", path, "error", err)
		}
	}
	return check_addons(app, id_list)
}
