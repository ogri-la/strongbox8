package strongbox

import (
	"bw/core"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// deleting what strongbox downloaded, when the user asks.
// clj: `core.clj/delete-downloaded-addon-zips!`, `delete-catalogue-files!`, `clear-all-temp-files!`

// "everyaddon--1-2-3.zip" but not "My--Backup.zip": both sides are made by `slugify`.
var DOWNLOADED_ZIP_REGEX = regexp.MustCompile(`^[a-z0-9_-]*--[a-z0-9_-]*\.zip$`)

// returns `true` when `file_name` is one strongbox saves a downloaded zip under, see
// `downloaded_addon_fname`.
func is_downloaded_zip(file_name string) bool {
	return DOWNLOADED_ZIP_REGEX.MatchString(file_name)
}

// deletes the regular files directly inside `dir` whose names `match` accepts.
// returns the number deleted. a file that cannot be deleted does not stop the others, and is in
// the error returned.
func delete_files(dir PathToDir, match func(file_name string) bool) (int, error) {
	entry_list, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	deleted := 0
	err_list := []error{}
	for _, entry := range entry_list {
		if !entry.Type().IsRegular() || !match(entry.Name()) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			err_list = append(err_list, err)
			continue
		}
		deleted++
	}
	return deleted, errors.Join(err_list...)
}

// deletes every zip strongbox downloaded to the selected addons dir.
func ClearAddonZips(app *core.App) error {
	addons_dir, err := install_target_dir(app)
	if err != nil {
		return err
	}
	unlock := lock_addons_dir(addons_dir.Path)
	defer unlock()
	deleted, err := delete_files(addons_dir.Path, is_downloaded_zip)
	slog.Info("deleted downloaded addon zips", "addons-dir", addons_dir.Path, "num-files", deleted)
	return err
}

// deletes every downloaded catalogue. the catalogue in state stays there until the next
// refresh, and the user catalogue is never deleted.
func ClearCatalogues(app *core.App) error {
	dir := filepath.Dir(CataloguePath(app, "any"))
	user_catalogue := app.State().GetKeyVal("strongbox.paths.user-catalogue-file")
	deleted, err := delete_files(dir, func(file_name string) bool {
		return strings.HasSuffix(file_name, "-catalogue.json") && filepath.Join(dir, file_name) != user_catalogue
	})
	slog.Info("deleted downloaded catalogues", "num-files", deleted)
	return err
}

// deletes stored HTTP responses, downloaded catalogues, log files and, when there is an available addons
// dir, its downloaded zips. a failure of one does not stop the others.
func ClearAll(app *core.App) error {
	err_list := []error{app.ClearHTTPCache(), ClearCatalogues(app), app.ClearLogFiles()}
	if can_install(app) {
		err_list = append(err_list, ClearAddonZips(app))
	}
	return errors.Join(err_list...)
}
