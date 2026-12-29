package strongbox

import (
	"bw/core"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// --- Catalogue Addon

// an addon as described by a catalogue, before it is matched against anything installed.
// previously 'summary' or 'addon summary'.
type CatalogueAddon struct {
	URL             string        `json:"url"`
	Name            string        `json:"name"` // normalised name
	Label           string        `json:"label"`
	Description     string        `json:"description"`
	TagList         []string      `json:"tag-list"`
	UpdatedDate     time.Time     `json:"updated-date"`
	CreatedDate     time.Time     `json:"created-date"`
	DownloadCount   int           `json:"download-count"`
	Source          Source        `json:"source"`
	SourceID        FlexString    `json:"source-id"`
	GameTrackIDList []GameTrackID `json:"game-track-list"`

	// derived, never stored
	starred     bool // the addon is in the user catalogue
	installed   bool // an addon in the selected addons dir is matched to it
	installable bool // there is a selected addons dir to install it into
}

var _ core.ItemInfo = (*CatalogueAddon)(nil)
var _ core.SortableItem = (*CatalogueAddon)(nil)

// returns the key identifying an addon on a host: its source and source ID.
// GitHub and GitLab paths are case-insensitive, so their source IDs are lowercased and
// "Owner/Repo" and "owner/repo" are one addon:
//
//	github, "Ogri-La/EveryAddon"  "github/ogri-la/everyaddon"
//	wowinterface, "12345"         "wowinterface/12345"
func source_key(source Source, source_id string) string {
	switch source {
	case SOURCE_GITHUB, SOURCE_GITLAB:
		source_id = strings.ToLower(source_id)
	}
	return source + "/" + source_id
}

// returns the key identifying a catalogue addon across catalogues, see `source_key`.
func (ca CatalogueAddon) Key() string {
	return source_key(ca.Source, string(ca.SourceID))
}

// returns `true` when the addon is in the user catalogue.
func (ca CatalogueAddon) Starred() bool {
	return ca.starred
}

// returns `true` when an addon in the selected addons dir is matched to this one.
func (ca CatalogueAddon) Installed() bool {
	return ca.installed
}

// reads a catalogue addon, accepting timestamps in several formats.
// an unparseable timestamp becomes the zero time rather than an error: a bad date should
// not discard an otherwise usable addon.
func (ca *CatalogueAddon) UnmarshalJSON(data []byte) error {
	// dates are read as strings first so they can be parsed leniently below
	type TempCatalogueAddon struct {
		URL             string        `json:"url"`
		Name            string        `json:"name"`
		Label           string        `json:"label"`
		Description     string        `json:"description"`
		TagList         []string      `json:"tag-list"`
		UpdatedDate     string        `json:"updated-date"`
		CreatedDate     string        `json:"created-date"`
		DownloadCount   int           `json:"download-count"`
		Source          Source        `json:"source"`
		SourceID        FlexString    `json:"source-id"`
		GameTrackIDList []GameTrackID `json:"game-track-list"`
	}

	var temp TempCatalogueAddon
	if err := json.Unmarshal(data, &temp); err != nil {
		return err
	}

	ca.URL = temp.URL
	ca.Name = temp.Name
	ca.Label = temp.Label
	ca.Description = temp.Description
	ca.TagList = temp.TagList
	ca.DownloadCount = temp.DownloadCount
	ca.Source = temp.Source
	ca.SourceID = temp.SourceID
	ca.GameTrackIDList = temp.GameTrackIDList

	ca.CreatedDate = parseFlexibleTimestamp(temp.CreatedDate)
	ca.UpdatedDate = parseFlexibleTimestamp(temp.UpdatedDate)

	return nil
}

// returns the given `dateStr` as a time, trying several formats.
// returns the zero time when the string is empty or matches no known format.
func parseFlexibleTimestamp(dateStr string) time.Time {
	if dateStr == "" {
		return time.Time{}
	}

	formats := []string{
		time.RFC3339,             // "2006-01-02T15:04:05Z07:00"
		"2006-01-02T15:04Z07:00", // "2024-04-23T16:09Z" (missing seconds)
		"2006-01-02T15:04:05Z",   // "2006-01-02T15:04:05Z"
		"2006-01-02T15:04Z",      // "2006-01-02T15:04Z"
	}

	for _, format := range formats {
		if parsed, err := time.Parse(format, dateStr); err == nil {
			return parsed
		}
	}

	slog.Debug("failed to parse timestamp, using zero time", "timestamp", dateStr)
	return time.Time{}
}

func (ca CatalogueAddon) ItemKeys() []string {
	return []string{
		core.ITEM_FIELD_URL,
		core.ITEM_FIELD_NAME,
		core.ITEM_FIELD_DESC,
		"source",
		core.ITEM_FIELD_DATE_UPDATED,
		core.ITEM_FIELD_DATE_CREATED,
		"downloads",
		"tags",
		"starred",
		"install",
	}
}

// returns the text of the install column: "installed", "install" when it can be, or "".
func (ca CatalogueAddon) install_text() string {
	switch {
	case ca.installed:
		return "installed"
	case ca.installable:
		return "install"
	}
	return ""
}

func (ca CatalogueAddon) ItemMap() map[string]string {
	var created_str, updated_str string

	if ca.CreatedDate.IsZero() {
		created_str = ""
	} else if created_formatted, err := core.FormatTimeHumanOffset(ca.CreatedDate); err != nil {
		slog.Error("failed to format created date", "catalogue-addon", ca.Name, "created", ca.CreatedDate, "error", err)
		created_str = ""
	} else {
		created_str = created_formatted
	}

	if ca.UpdatedDate.IsZero() {
		updated_str = ""
	} else if updated_formatted, err := core.FormatTimeHumanOffset(ca.UpdatedDate); err != nil {
		slog.Error("failed to format updated date", "catalogue-addon", ca.Name, "updated", ca.UpdatedDate, "error", err)
		updated_str = ""
	} else {
		updated_str = updated_formatted
	}

	return map[string]string{
		core.ITEM_FIELD_URL:          ca.URL,
		core.ITEM_FIELD_NAME:         ca.Label,
		core.ITEM_FIELD_DESC:         ca.Description,
		"source":                     ca.Source,
		core.ITEM_FIELD_DATE_UPDATED: updated_str,
		core.ITEM_FIELD_DATE_CREATED: created_str,
		"downloads":                  core.FormatCount(int64(ca.DownloadCount)),
		"tags":                       strings.Join(ca.TagList, TAG_SEPARATOR),
		"starred":                    map[bool]string{true: symbol_starred, false: symbol_not_starred}[ca.starred],
		"install":                    ca.install_text(),
		"normalised-name":            ca.Name,
	}
}

func (ca CatalogueAddon) ItemSortMap() map[string]string {
	return map[string]string{
		core.ITEM_FIELD_DATE_UPDATED: core.SortableTime(ca.UpdatedDate),
		core.ITEM_FIELD_DATE_CREATED: core.SortableTime(ca.CreatedDate),
		"downloads":                  core.SortableInt(int64(ca.DownloadCount)),
	}
}

func (ca CatalogueAddon) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}

func (ca CatalogueAddon) ItemChildren(app *core.App) []core.Result {
	return nil
}

// --- Catalogue Location

type CatalogueLocation struct {
	Name   string `json:"name"`   // "short"
	Label  string `json:"label"`  // "Short"
	Source string `json:"source"` // "https://someurl.org/path/to/catalogue.json"
}

var _ core.ItemInfo = (*CatalogueLocation)(nil)

func (cl CatalogueLocation) ItemKeys() []string {
	return []string{
		core.ITEM_FIELD_NAME,
		core.ITEM_FIELD_URL,
	}
}

func (cl CatalogueLocation) ItemMap() map[string]string {
	return map[string]string{
		core.ITEM_FIELD_NAME: cl.Label,
		core.ITEM_FIELD_URL:  cl.Source,
	}
}

// a CatalogueLocation doesn't have children,
// but a Catalogue that extends a CatalogueLocation *does*.
func (cl CatalogueLocation) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}

func (cl CatalogueLocation) ItemChildren(app *core.App) []core.Result {
	return nil
}

// --- Catalogue

type CatalogueSpec struct {
	Version int `json:"version"`
}

type Catalogue struct {
	CatalogueLocation
	Spec             CatalogueSpec    `json:"spec"`
	Datestamp        string           `json:"datestamp"` // "2026-10-03"
	Total            int              `json:"total"`
	AddonSummaryList []CatalogueAddon `json:"addon-summary-list"`
}

func (c Catalogue) ItemKeys() []string {
	return []string{
		core.ITEM_FIELD_NAME,
		core.ITEM_FIELD_URL,
		core.ITEM_FIELD_VERSION,
		core.ITEM_FIELD_DATE_UPDATED,
		"total",
	}
}

func (c Catalogue) ItemMap() map[string]string {
	return map[string]string{
		core.ITEM_FIELD_NAME:         c.Label,
		core.ITEM_FIELD_URL:          c.Source,
		core.ITEM_FIELD_VERSION:      strconv.Itoa(c.Total),
		core.ITEM_FIELD_DATE_UPDATED: c.Datestamp,
		"total":                      strconv.Itoa(c.Total),
	}
}

// eager: the search tab lists the addons without the catalogue row being expanded.
func (c Catalogue) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_TRUE
}

// returns the ID of the result of the catalogue addon `ca`.
func catalogue_addon_id(ca CatalogueAddon) string {
	return "catalogue-addon:" + ca.Key()
}

// returns the catalogue's addons, one result per addon, each identified by its key so
// reloading the catalogue gives the same IDs.
// returns the result `r` holding `ca`, muted when it is installed.
func tag_catalogue_addon_result(r core.Result, ca CatalogueAddon) core.Result {
	r.Item = ca
	r.Tags.Remove(core.TAG_MUTED)
	if ca.installed {
		r.Tags.Add(core.TAG_MUTED)
	}
	return r
}

func (c Catalogue) ItemChildren(_ *core.App) []core.Result {
	result_list := make([]core.Result, 0, len(c.AddonSummaryList))
	for _, addon := range c.AddonSummaryList {
		r := core.MakeResult(NS_CATALOGUE_ADDON, addon, catalogue_addon_id(addon))
		result_list = append(result_list, tag_catalogue_addon_result(r, addon))
	}
	return result_list
}

var _ core.ItemInfo = (*Catalogue)(nil)

// the user's own catalogue. kept in state for reference, its addons are listed through the
// combined catalogue.
type UserCatalogue struct {
	Catalogue
}

func (uc UserCatalogue) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}

func (uc UserCatalogue) ItemChildren(_ *core.App) []core.Result {
	return nil
}

// the selected catalogue as downloaded, before the user catalogue is combined with it.
// kept so the two can be combined again when the user catalogue changes.
type SelectedCatalogue struct {
	Catalogue
}

func (sc SelectedCatalogue) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	return core.ITEM_CHILDREN_LOAD_FALSE
}

func (sc SelectedCatalogue) ItemChildren(_ *core.App) []core.Result {
	return nil
}

// ---

// how long a downloaded catalogue is used before it is downloaded again.
const CATALOGUE_MAX_AGE = time.Hour

// the longest catalogue addon description kept.
const CATALOGUE_DESCRIPTION_MAX = 255

// the catalogue format version strongbox reads.
const CATALOGUE_VERSION = 2

func catalogue_local_path(data_dir string, filename string) string {
	return filepath.Join(data_dir, filename+"-catalogue.json")
}

// returns the local path of the catalogue with the given `catalogue_name`.
// panics if the catalogue directory has not been set in state yet.
func CataloguePath(app *core.App, catalogue_name string) string {
	val := app.State().GetKeyAnyVal("strongbox.paths.catalogue-dir")
	if val == nil {
		panic("attempted to access strongbox.paths.catalogue-dir before it was present")
	}
	return catalogue_local_path(val.(string), catalogue_name)
}

// the fields every catalogue entry must have, checked before the entry is used.
type catalogue_addon_required struct {
	URL             lenient[string]        `json:"url"`
	Name            lenient[string]        `json:"name"`
	Label           lenient[string]        `json:"label"`
	UpdatedDate     lenient[string]        `json:"updated-date"`
	Source          lenient[string]        `json:"source"`
	SourceID        lenient[FlexString]    `json:"source-id"`
	GameTrackIDList lenient[[]GameTrackID] `json:"game-track-list"`
}

// returns the first required field, in field order, a catalogue entry is missing, or "".
func missing_catalogue_field(req catalogue_addon_required) string {
	// a sequence, not a map, so the field named is the same every time
	for _, check := range []struct {
		field string
		ok    bool
	}{
		{"url", req.URL.ok() && req.URL.Val != ""},
		{"name", req.Name.ok() && req.Name.Val != ""},
		{"label", req.Label.ok() && req.Label.Val != ""},
		{"updated-date", req.UpdatedDate.ok() && req.UpdatedDate.Val != ""},
		{"source", req.Source.ok() && req.Source.Val != ""},
		{"source-id", req.SourceID.ok() && req.SourceID.Val != ""},
		{"game-track-list", req.GameTrackIDList.ok()},
	} {
		if !check.ok {
			return check.field
		}
	}
	return ""
}

// the most tags a catalogue entry may have.
const CATALOGUE_TAG_MAX = 32

// returns nil when the fields of the catalogue entry `ca` meet the catalogue's rules,
// otherwise an error naming the first field that fails. see the `strongbox/catalogue` spec.
// the entry's URL must be a URL from input on its source's web host naming the same addon
// as its source ID.
func catalogue_entry_error(ca CatalogueAddon) error {
	field := func(name string, err error) error {
		return fmt.Errorf("%s: %w", name, err)
	}
	if !SUPPORTED_HOSTS.Contains(ca.Source) {
		return field("source", fmt.Errorf("%w: unsupported source %q", ErrInvalidInput, ca.Source))
	}
	if err := valid_source_id(ca.Source, string(ca.SourceID)); err != nil {
		return field("source-id", err)
	}
	if utf8.RuneCountInString(ca.URL) > 255 {
		return field("url", fmt.Errorf("%w: longer than 255 characters", ErrInvalidInput))
	}
	host, _ := addon_source(ca.Source)
	url_source_id, ok := host.ParseURL(ca.URL)
	if !ok || !strings.EqualFold(url_source_id, string(ca.SourceID)) {
		return field("url", fmt.Errorf("%w: %q does not name %s %s", ErrInvalidInput, ca.URL, ca.Source, ca.SourceID))
	}
	if err := valid_slug(ca.Name, 128); err != nil {
		return field("name", err)
	}
	if ca.Label == "" {
		return field("label", fmt.Errorf("%w: empty", ErrInvalidInput))
	}
	if err := valid_text(ca.Label, 128, false); err != nil {
		return field("label", err)
	}
	if err := valid_text(ca.Description, math.MaxInt, true); err != nil {
		return field("description", err)
	}
	if len(ca.TagList) > CATALOGUE_TAG_MAX {
		return field("tag-list", fmt.Errorf("%w: more than %d tags", ErrInvalidInput, CATALOGUE_TAG_MAX))
	}
	for _, tag := range ca.TagList {
		if tag == "" {
			return field("tag-list", fmt.Errorf("%w: empty tag", ErrInvalidInput))
		}
		if err := valid_text(tag, 64, false); err != nil {
			return field("tag-list", err)
		}
	}
	return nil
}

// returns `ca`, built from a host's response, when it meets the catalogue's rules,
// otherwise an error wrapping `ErrInvalidInput`. the user catalogue stores such entries,
// and reads them back with the same rules.
func checked_catalogue_addon(ca CatalogueAddon) (CatalogueAddon, error) {
	if err := catalogue_entry_error(ca); err != nil {
		return CatalogueAddon{}, fmt.Errorf("%s %s: %w", ca.Source, ca.SourceID, err)
	}
	return ca, nil
}

// returns the catalogue in the file contents `b`, tagged with `cat_loc`.
// the catalogue must be a v2 catalogue whose total matches its entries, otherwise an
// error is returned. a bad entry, including one failing `catalogue_entry_error`, is
// discarded with an issue, leaving the rest. entries from hosts that no longer exist are
// discarded, unknown game tracks are removed from an entry, descriptions are truncated
// and URLs lose their query and fragment.
// the fields the strongbox catalogue builder may omit (`description`, `created-date`,
// `download-count`, `tag-list`) are optional.
// clj: `catalogue.clj/read-catalogue`, `validate`
func parse_catalogue(b []byte, cat_loc CatalogueLocation) (Catalogue, []Issue, error) {
	raw := struct {
		Spec             CatalogueSpec     `json:"spec"`
		Datestamp        string            `json:"datestamp"`
		Total            *int              `json:"total"`
		AddonSummaryList []json.RawMessage `json:"addon-summary-list"`
	}{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Catalogue{}, nil, fmt.Errorf("catalogue is not valid: %w", err)
	}
	if raw.Spec.Version != CATALOGUE_VERSION {
		return Catalogue{}, nil, fmt.Errorf("catalogue version %d is not supported", raw.Spec.Version)
	}
	if raw.Total == nil || *raw.Total != len(raw.AddonSummaryList) {
		return Catalogue{}, nil, fmt.Errorf("catalogue total does not match its %d entries", len(raw.AddonSummaryList))
	}
	if _, err := time.Parse("2006-01-02", raw.Datestamp); err != nil {
		return Catalogue{}, nil, fmt.Errorf("catalogue datestamp is not a date: %q", raw.Datestamp)
	}

	issue_list := []Issue{}
	seen := map[string]bool{}
	addon_list := make([]CatalogueAddon, 0, len(raw.AddonSummaryList))
	for i, entry := range raw.AddonSummaryList {
		req := catalogue_addon_required{}
		if err := json.Unmarshal(entry, &req); err != nil {
			issue_list = append(issue_list, discard_issue("discarding catalogue entry %d, it is not an object", i+1))
			continue
		}
		if field := missing_catalogue_field(req); field != "" {
			issue_list = append(issue_list, discard_issue("discarding catalogue entry %d, it has no '%s'", i+1, field))
			continue
		}
		ca := CatalogueAddon{}
		if err := json.Unmarshal(entry, &ca); err != nil {
			issue_list = append(issue_list, discard_issue("discarding catalogue entry %d: %s", i+1, err))
			continue
		}
		if DISABLED_HOSTS.Contains(ca.Source) {
			issue_list = append(issue_list, discard_issue("discarding catalogue entry %d, %s: %s no longer exists", i+1, ca.Key(), ca.Source))
			continue
		}
		if err := catalogue_entry_error(ca); err != nil {
			issue_list = append(issue_list, discard_issue("discarding catalogue entry %d, %s: %s", i+1, ca.Key(), err))
			continue
		}
		if u, err := parse_input_url(ca.URL); err == nil {
			ca.URL = u.String()
		}
		if seen[ca.Key()] {
			issue_list = append(issue_list, discard_issue("discarding duplicate catalogue entry: %s", ca.Key()))
			continue
		}
		seen[ca.Key()] = true

		game_track_list := []GameTrackID{}
		for _, gt := range ca.GameTrackIDList {
			if SUPPORTED_GAME_TRACKS.Contains(gt) {
				game_track_list = append(game_track_list, gt)
			} else {
				issue_list = append(issue_list, debug_issue("removing unknown game track '%s' from catalogue entry: %s", gt, ca.Key()))
			}
		}
		ca.GameTrackIDList = game_track_list
		if ca.TagList == nil {
			ca.TagList = []string{}
		}
		if utf8.RuneCountInString(ca.Description) > CATALOGUE_DESCRIPTION_MAX {
			ca.Description = string([]rune(ca.Description)[:CATALOGUE_DESCRIPTION_MAX])
		}
		addon_list = append(addon_list, ca)
	}

	return Catalogue{
		CatalogueLocation: cat_loc,
		Spec:              raw.Spec,
		Datestamp:         raw.Datestamp,
		Total:             len(addon_list),
		AddonSummaryList:  addon_list,
	}, issue_list, nil
}

// reads the catalogue at the given `catalogue_path`, tagged with `cat_loc`.
// returns an error when the file is missing, unreadable or not a valid catalogue.
// clj: `catalogue.clj/read-catalogue`
func read_catalogue_file(cat_loc CatalogueLocation, catalogue_path PathToFile) (Catalogue, error) {
	b, err := os.ReadFile(catalogue_path)
	if err != nil {
		return Catalogue{}, fmt.Errorf("failed to read catalogue: %w", err)
	}
	cat, issue_list, err := parse_catalogue(b, cat_loc)
	if err != nil {
		return Catalogue{}, err
	}
	log_issues(issue_list, catalogue_path)
	return cat, nil
}

// returns the catalogue that is listed and matched against: every entry of `selected`,
// plus the entries of `user` that `selected` lacks.
// an entry in both comes from `selected` whole. no entry ever mixes fields from both.
// entries in `user` are starred.
// a map keyed by source and source ID, so the combination is one pass over each list.
func combine_catalogues(selected Catalogue, user Catalogue) Catalogue {
	user_keys := map[string]bool{}
	for _, ca := range user.AddonSummaryList {
		user_keys[ca.Key()] = true
	}
	combined := selected
	seen := map[string]bool{}
	combined.AddonSummaryList = make([]CatalogueAddon, 0, len(selected.AddonSummaryList)+len(user.AddonSummaryList))
	for _, ca := range selected.AddonSummaryList {
		ca.starred = user_keys[ca.Key()]
		seen[ca.Key()] = true
		combined.AddonSummaryList = append(combined.AddonSummaryList, ca)
	}
	for _, ca := range user.AddonSummaryList {
		if seen[ca.Key()] {
			continue
		}
		ca.starred = true
		combined.AddonSummaryList = append(combined.AddonSummaryList, ca)
	}
	combined.Total = len(combined.AddonSummaryList)
	return combined
}

// returns all `CatalogueLocation` items in app state as a map keyed by catalogue name.
func catalogue_loc_map(app *core.App) map[string]CatalogueLocation {
	idx := map[string]CatalogueLocation{}
	for _, result := range app.GetResultList() {
		if result.NS == NS_CATALOGUE_LOC {
			idx[result.Item.(CatalogueLocation).Name] = result.Item.(CatalogueLocation)
		}
	}
	return idx
}

// returns the selected catalogue location, falling back to the first catalogue location
// when the selection is unknown.
// returns an error only when there are no catalogue locations at all.
// clj: `core.clj/current-catalogue`
func current_catalogue_location(app *core.App) (CatalogueLocation, error) {
	settings := FindSettings(app)
	for _, cl := range settings.CatalogueLocationList {
		if cl.Name == settings.Preferences.SelectedCatalogue {
			return cl, nil
		}
	}
	if len(settings.CatalogueLocationList) > 0 {
		return settings.CatalogueLocationList[0], nil
	}
	return CatalogueLocation{}, errors.New("no catalogues available")
}

// returns `true` when the file at `path` is missing, or was written `max_age` or more
// before `now`.
func file_stale(path string, max_age time.Duration, now time.Time) bool {
	stat, err := os.Stat(path)
	if err != nil {
		return true
	}
	return now.Sub(stat.ModTime()) >= max_age
}

// downloads the catalogue `cat_loc` to `local_path` when the local copy is missing or
// stale, or always when `force`.
// a failed download leaves any local copy as it was and is logged at WARN.
// returns an error when the download failed.
// clj: `core.clj/download-catalogue`
func download_catalogue(app *core.App, cat_loc CatalogueLocation, local_path PathToFile, force bool, now time.Time) error {
	if !force && !file_stale(local_path, CATALOGUE_MAX_AGE, now) {
		slog.Debug("catalogue is fresh, not downloading", "catalogue", local_path)
		return nil
	}
	if err := core.MakeParents(local_path); err != nil {
		return err
	}
	slog.Info("downloading catalogue", "catalogue", cat_loc.Name)
	err := app.DownloadFile(cat_loc.Source, local_path, MAX_CATALOGUE_BYTES, nil)
	if err != nil {
		slog.Warn("failed to download catalogue", "catalogue", cat_loc.Name, "url", cat_loc.Source, "error", err)
		return err
	}
	return nil
}

// returns the catalogue `cat_loc`, downloading it when the local copy is missing or stale.
// a local copy that cannot be read is deleted and downloaded once more.
// returns an error when no usable catalogue can be had.
// clj: `core.clj/load-current-catalogue`
func fetch_catalogue(app *core.App, cat_loc CatalogueLocation, now time.Time) (Catalogue, error) {
	local_path := CataloguePath(app, cat_loc.Name)
	download_catalogue(app, cat_loc, local_path, false, now) // a failure keeps the old copy, if any

	cat, err := read_catalogue_file(cat_loc, local_path)
	if err == nil {
		return cat, nil
	}
	if !core.FileExists(local_path) {
		return Catalogue{}, fmt.Errorf("no catalogue available: %w", err)
	}

	slog.Warn("local catalogue cannot be read, downloading it again", "catalogue", local_path, "error", err)
	os.Remove(local_path)
	if derr := download_catalogue(app, cat_loc, local_path, true, now); derr != nil {
		return Catalogue{}, fmt.Errorf("failed to download catalogue again: %w", derr)
	}
	cat, err = read_catalogue_file(cat_loc, local_path)
	if err != nil {
		slog.Error("downloaded catalogue cannot be read either, no catalogue is loaded", "catalogue", local_path, "error", err)
		return Catalogue{}, err
	}
	return cat, nil
}

// returns `state` with the result `root` and its descendents replacing any existing
// result with the same ID and that result's descendents.
func replace_subtree(old_state core.State, root core.Result) core.State {
	old_list := old_state.GetResults()
	stale := core.DescendentIDs(old_list, root.ID)
	stale.Add(root.ID)
	new_list := make([]core.Result, 0, len(old_list))
	for _, r := range old_list {
		if !stale.Contains(r.ID) {
			new_list = append(new_list, r)
		}
	}
	old_state.Root.Item = append(new_list, root)
	return old_state
}

// returns `true` when a catalogue has been loaded into state.
// clj: `core.clj/db-catalogue-loaded?`
func db_catalogue_loaded(app *core.App) bool {
	return app.HasResult(ID_CATALOGUE)
}

// returns `true` when a catalogue is loaded but holds no addons.
// returns an error when no catalogue is loaded: an unloaded catalogue has no length to
// report, which is distinct from a loaded one holding zero addons.
func db_catalogue_empty(app *core.App) (bool, error) {
	res := app.GetResult(ID_CATALOGUE)
	if res == nil {
		return false, errors.New("catalogue not loaded")
	}
	cat, is_cat := res.Item.(Catalogue)
	if !is_cat {
		return false, fmt.Errorf("result with the catalogue ID is not a catalogue: %T", res.Item)
	}
	return len(cat.AddonSummaryList) == 0, nil
}

// returns the catalogue in state, combined with the user catalogue, or `false` when none
// is loaded.
func loaded_catalogue(app *core.App) (Catalogue, bool) {
	r := app.GetResult(ID_CATALOGUE)
	if r == nil {
		return Catalogue{}, false
	}
	cat, ok := r.Item.(Catalogue)
	return cat, ok
}

// returns the user catalogue in state, or an empty one.
func loaded_user_catalogue(app *core.App) Catalogue {
	r := app.GetResult(ID_USER_CATALOGUE)
	if r == nil {
		return Catalogue{}
	}
	uc, ok := r.Item.(UserCatalogue)
	if !ok {
		return Catalogue{}
	}
	return uc.Catalogue
}

// returns the selected catalogue in state, before it was combined, or an empty one.
func loaded_selected_catalogue(app *core.App) Catalogue {
	r := app.GetResult(ID_SELECTED_CATALOGUE)
	if r == nil {
		return Catalogue{}
	}
	sc, ok := r.Item.(SelectedCatalogue)
	if !ok {
		return Catalogue{}
	}
	return sc.Catalogue
}

// puts `selected` combined with `user` into state as the catalogue, plus each of them on
// its own, replacing what was there in one state update.
func catalogue_to_state(app *core.App, selected Catalogue, user Catalogue) {
	combined := combine_catalogues(selected, user)
	app.UpdateState(func(old_state core.State) core.State {
		old_state = replace_subtree(old_state, core.MakeResult(NS_CATALOGUE_USER, UserCatalogue{user}, ID_USER_CATALOGUE))
		old_state = replace_subtree(old_state, core.MakeResult(NS_CATALOGUE_SELECTED, SelectedCatalogue{selected}, ID_SELECTED_CATALOGUE))
		// marked now, as the addons are not yet results of their own
		if settings, err := find_settings(&old_state); err == nil {
			idx := find_installed_index(old_state.GetResults(), settings.Preferences.SelectedAddonsDir)
			combined.AddonSummaryList = Map(combined.AddonSummaryList, idx.mark)
		}
		return replace_subtree(old_state, core.MakeResult(NS_CATALOGUE, combined, ID_CATALOGUE))
	}).Wait()
}

// loads the selected catalogue, downloading it when stale, and the user catalogue, into
// state.
// the user catalogue is loaded even when the selected catalogue cannot be, so its addons
// can still be found and matched.
// returns an error when the selected catalogue could not be loaded.
// clj: `core.clj/db-load-catalogue`
func LoadCatalogue(app *core.App) error {
	user := read_user_catalogue(app.State().GetKeyVal("strongbox.paths.user-catalogue-file"))
	cat_loc, err := current_catalogue_location(app)
	if err != nil {
		catalogue_to_state(app, Catalogue{}, user)
		return err
	}
	selected, err := fetch_catalogue(app, cat_loc, time.Now())
	if err != nil {
		catalogue_to_state(app, Catalogue{CatalogueLocation: cat_loc}, user)
		return err
	}
	catalogue_to_state(app, selected, user)
	return nil
}

// selects the catalogue named `name`, saves the settings and loads it.
// returns an error when there is no such catalogue location.
func SwitchCatalogue(app *core.App, name string) error {
	settings := FindSettings(app)
	known := false
	for _, cl := range settings.CatalogueLocationList {
		known = known || cl.Name == name
	}
	if !known {
		return fmt.Errorf("unknown catalogue: %s", name)
	}
	apply_settings(app, func(s Settings) Settings {
		s.Preferences.SelectedCatalogue = name
		return s
	})
	return LoadCatalogue(app)
}

// --- user catalogue

// how old the user catalogue may get before a scheduled refresh updates it.
const USER_CATALOGUE_MAX_AGE = 28 * 24 * time.Hour

// returns the user catalogue at `path`, or an empty one when it is missing.
// an unreadable user catalogue is logged at WARN and read as empty. an entry discarded
// from it is logged at WARN, the user chose it. either way the file is preserved before
// anything is written over it, see `write_user_catalogue`.
// clj: `core.clj/get-user-catalogue`
func read_user_catalogue(path PathToFile) Catalogue {
	empty := Catalogue{Spec: CatalogueSpec{Version: CATALOGUE_VERSION}, AddonSummaryList: []CatalogueAddon{}}
	if path == "" || !core.FileExists(path) {
		return empty
	}
	b, err := os.ReadFile(path)
	if err != nil {
		slog.Warn("user catalogue cannot be read", "user-catalogue", path, "error", err)
		return empty
	}
	cat, issue_list, err := parse_catalogue(b, CatalogueLocation{Name: "user", Label: "User catalogue"})
	if err != nil {
		slog.Warn("user catalogue cannot be read, it will be preserved when next changed", "user-catalogue", path, "error", err)
		return empty
	}
	for i, issue := range issue_list {
		if issue.Discarded {
			issue_list[i].Level = slog.LevelWarn
			issue_list[i].Message += ". the user catalogue will be preserved when next changed"
		}
	}
	log_issues(issue_list, path)
	return cat
}

// returns `true` when `issue_list` discarded part of its input.
func discarded(issue_list []Issue) bool {
	return slices.ContainsFunc(issue_list, func(i Issue) bool { return i.Discarded })
}

// writes `cat` to `path` as the user catalogue, dated `now`, atomically.
// an existing file that cannot be read, or that had entries discarded when read, is first
// copied aside so it is never lost.
// clj: `core.clj/write-user-catalogue!`
func write_user_catalogue(path PathToFile, cat Catalogue, now time.Time) error {
	if core.FileExists(path) {
		if b, err := os.ReadFile(path); err == nil {
			if _, issue_list, perr := parse_catalogue(b, CatalogueLocation{}); perr != nil || discarded(issue_list) {
				copy_path := invalid_copy_path(path, now)
				if werr := os.WriteFile(copy_path, b, 0o600); werr != nil {
					return fmt.Errorf("refusing to overwrite unreadable user catalogue that could not be preserved: %w", werr)
				}
				slog.Warn("preserved unreadable user catalogue", "user-catalogue", path, "preserved-as", copy_path)
			}
		}
	}
	out := struct {
		Spec             CatalogueSpec    `json:"spec"`
		Datestamp        string           `json:"datestamp"`
		Total            int              `json:"total"`
		AddonSummaryList []CatalogueAddon `json:"addon-summary-list"`
	}{
		Spec:             CatalogueSpec{Version: CATALOGUE_VERSION},
		Datestamp:        now.UTC().Format("2006-01-02"),
		Total:            len(cat.AddonSummaryList),
		AddonSummaryList: cat.AddonSummaryList,
	}
	if out.AddonSummaryList == nil {
		out.AddonSummaryList = []CatalogueAddon{}
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	return write_atomic(path, b)
}

// returns `cat` with `ca` added, replacing any entry with the same key.
// clj: `core.clj/add-user-addon!`
func user_catalogue_add(cat Catalogue, ca CatalogueAddon) Catalogue {
	ca.starred = false
	list := slices.DeleteFunc(slices.Clone(cat.AddonSummaryList), func(x CatalogueAddon) bool { return x.Key() == ca.Key() })
	cat.AddonSummaryList = append(list, ca)
	cat.Total = len(cat.AddonSummaryList)
	return cat
}

// returns `cat` without the entry with key `key`.
// clj: `core.clj/remove-user-addon!`
func user_catalogue_remove(cat Catalogue, key string) Catalogue {
	cat.AddonSummaryList = slices.DeleteFunc(slices.Clone(cat.AddonSummaryList), func(x CatalogueAddon) bool { return x.Key() == key })
	cat.Total = len(cat.AddonSummaryList)
	return cat
}

// held while the user catalogue file is read, changed and written, so concurrent changes,
// such as a star during a background refresh, are never lost from the file.
var user_catalogue_lock sync.Mutex

// changes the user catalogue with `fn`, writes it and puts it into state alongside the
// selected catalogue. changes are applied one at a time.
func update_user_catalogue(app *core.App, fn func(Catalogue) Catalogue) error {
	user_catalogue_lock.Lock()
	defer user_catalogue_lock.Unlock()
	path := app.State().GetKeyVal("strongbox.paths.user-catalogue-file")
	user := fn(read_user_catalogue(path))
	if err := write_user_catalogue(path, user, time.Now()); err != nil {
		return fmt.Errorf("failed to write user catalogue: %w", err)
	}
	catalogue_to_state(app, loaded_selected_catalogue(app), user)
	return nil
}

// shows on each installed addon matched to the catalogue addon `key` whether that is `starred`. its
// match is otherwise as it was.
func star_installed(app *core.App, key string, starred bool) {
	id_list := []string{}
	for _, r := range app.FilterResultListByNS(NS_ADDON) {
		if a, is_addon := r.Item.(Addon); is_addon && a.CatalogueAddon != nil && a.CatalogueAddon.Key() == key {
			id_list = append(id_list, r.ID)
		}
	}
	for _, id := range id_list {
		app.UpdateResult(id, func(r core.Result) core.Result {
			a, is_addon := r.Item.(Addon)
			if !is_addon || a.CatalogueAddon == nil || a.CatalogueAddon.Key() != key {
				return r // changed since
			}
			ca := *a.CatalogueAddon
			ca.starred = starred
			a.CatalogueAddon = &ca
			r.Item = a
			return r
		}).Wait()
	}
}

// adds `ca` to the user catalogue.
// clj: `cli.clj/add-summary-to-user-catalogue`
func StarCatalogueAddon(app *core.App, ca CatalogueAddon) error {
	err := update_user_catalogue(app, func(cat Catalogue) Catalogue { return user_catalogue_add(cat, ca) })
	if err == nil {
		star_installed(app, ca.Key(), true)
	}
	return err
}

// removes `ca` from the user catalogue.
// clj: `cli.clj/remove-summary-from-user-catalogue`
func UnstarCatalogueAddon(app *core.App, ca CatalogueAddon) error {
	err := update_user_catalogue(app, func(cat Catalogue) Catalogue { return user_catalogue_remove(cat, ca.Key()) })
	if err == nil {
		star_installed(app, ca.Key(), false)
	}
	return err
}

// returns the user catalogue with every entry refreshed: replaced by the same addon from
// `full`, by source and source ID, or failing that found again with `find_addon`.
// an entry that cannot be found is kept as it is. a failure for one entry does not stop
// the others.
// clj: `core.clj/refresh-user-catalogue`, `refresh-user-catalogue-item`
func refresh_user_catalogue(user Catalogue, full Catalogue, find_addon func(CatalogueAddon) (CatalogueAddon, error)) Catalogue {
	full_idx := map[string]CatalogueAddon{} // key => catalogue addon
	for _, ca := range full.AddonSummaryList {
		full_idx[ca.Key()] = ca
	}
	refreshed := user
	refreshed.AddonSummaryList = make([]CatalogueAddon, 0, len(user.AddonSummaryList))
	for _, ca := range user.AddonSummaryList {
		if newer, present := full_idx[ca.Key()]; present {
			refreshed.AddonSummaryList = append(refreshed.AddonSummaryList, newer)
			continue
		}
		found, err := find_addon(ca)
		if err != nil {
			slog.Warn("failed to refresh user catalogue entry, keeping it", core.About(catalogue_addon_id(ca)), "addon", ca.Label, "error", err)
			refreshed.AddonSummaryList = append(refreshed.AddonSummaryList, ca)
			continue
		}
		refreshed.AddonSummaryList = append(refreshed.AddonSummaryList, found)
	}
	refreshed.Total = len(refreshed.AddonSummaryList)
	return refreshed
}

// returns `current` with each entry that was in `before` replaced by its refreshed entry
// in `refreshed`. `refreshed` is `before` refreshed, entry for entry, see
// `refresh_user_catalogue`.
// entries added to or removed from `current` since `before` was read keep that change.
func user_catalogue_apply_refresh(current Catalogue, before Catalogue, refreshed Catalogue) Catalogue {
	refreshed_idx := map[string]CatalogueAddon{} // key before the refresh => refreshed entry
	for i, ca := range before.AddonSummaryList {
		if i < len(refreshed.AddonSummaryList) {
			refreshed_idx[ca.Key()] = refreshed.AddonSummaryList[i]
		}
	}
	out := current
	out.AddonSummaryList = make([]CatalogueAddon, 0, len(current.AddonSummaryList))
	seen := map[string]bool{}
	for _, ca := range current.AddonSummaryList {
		if newer, present := refreshed_idx[ca.Key()]; present {
			ca = newer
		}
		if seen[ca.Key()] {
			continue
		}
		seen[ca.Key()] = true
		out.AddonSummaryList = append(out.AddonSummaryList, ca)
	}
	out.Total = len(out.AddonSummaryList)
	return out
}

// returns `true` when the user catalogue is due a scheduled refresh: the preference is on
// and it was last written `USER_CATALOGUE_MAX_AGE` or more before `now`.
// a user catalogue with no addons is never due.
// clj: `core.clj/scheduled-user-catalogue-refresh`
func user_catalogue_refresh_due(user Catalogue, keep_updated bool, now time.Time) bool {
	if !keep_updated || len(user.AddonSummaryList) == 0 {
		return false
	}
	dt, err := time.Parse("2006-01-02", user.Datestamp)
	if err != nil {
		return true
	}
	return now.Sub(dt) > USER_CATALOGUE_MAX_AGE
}

// refreshes every addon in the user catalogue from the full catalogue, or failing that
// from its host, then writes it once and puts it into state.
// a full catalogue that cannot be had is not an error: every entry is then looked up at
// its host.
// the lookups do not hold the user catalogue lock: an addon starred or unstarred while
// they run keeps that change, see `user_catalogue_apply_refresh`.
// clj: `core.clj/refresh-user-catalogue`
func RefreshUserCatalogue(app *core.App) error {
	path := app.State().GetKeyVal("strongbox.paths.user-catalogue-file")
	user := read_user_catalogue(path)
	if len(user.AddonSummaryList) == 0 {
		return nil
	}

	full_loc := CAT_FULL
	for _, cl := range FindSettings(app).CatalogueLocationList {
		if cl.Name == CAT_FULL.Name {
			full_loc = cl
		}
	}
	full, err := fetch_catalogue(app, full_loc, time.Now())
	if err != nil {
		slog.Warn("full catalogue unavailable, refreshing the user catalogue from each addon's host", "error", err)
	}

	find_addon := func(ca CatalogueAddon) (CatalogueAddon, error) {
		host, err := addon_source(ca.Source)
		if err != nil {
			return CatalogueAddon{}, err
		}
		return host.FindAddon(app, string(ca.SourceID))
	}

	job := app.StartJob("refreshing user catalogue", 0)
	defer job.Finish()
	refreshed := refresh_user_catalogue(user, full, find_addon)
	if err := update_user_catalogue(app, func(current Catalogue) Catalogue {
		return user_catalogue_apply_refresh(current, user, refreshed)
	}); err != nil {
		return err
	}
	slog.Info("user catalogue refreshed", "num-addons", len(refreshed.AddonSummaryList))
	return nil
}

// returns `true` when the search tab row `row` matches the search text `input`: its label,
// name or description contains it, compared case-insensitively. empty search text matches
// every row.
func CatalogueSearchFilter(input string, row map[string]string) bool {
	needle := strings.ToLower(strings.TrimSpace(input))
	if needle == "" {
		return true
	}
	for _, key := range []string{core.ITEM_FIELD_NAME, "normalised-name", core.ITEM_FIELD_DESC} {
		if strings.Contains(strings.ToLower(row[key]), needle) {
			return true
		}
	}
	return false
}
