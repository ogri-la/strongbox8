package strongbox

import (
	"bw/core"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/gosimple/slug"
)

// --- TOC
// subset of data parsed from .toc files

// todo: should a distinction be made between 'raw' and 'processed' values?
// for example, 'Title' and 'Notes' are raw, 'Label' is processed
type TOC struct {
	Title               string          // unmodified 'title' value. new in 8.0
	Notes               string          // 'description' in v7. some addons may use 'description' the majority use 'notes'
	URL                 string          // "file:///path/to/addon-dir/AdiBags/AdiBags.toc"
	InterfaceVersionSet mapset.Set[int] // game/WoW version 101001
	InstalledVersion    string          // Addon version "v1.200-beta-alpha-extreme"
	Ignored             bool            // indicates addon should be ignored
	SourceMapList       []SourceMap     // addon is available from different sources

	FileNameGameTrackID            GameTrackID             // game track from filename
	InterfaceVersionGameTrackIDSet mapset.Set[GameTrackID] // game track(s) from the interface version(s)

	// derived

	Name           string                  // a slugified/normalised 'label'
	Label          string                  // guaranteed representative value
	DirName        string                  // "EveryAddon" in "/path/to/addon-dir/EveryAddon/EveryAddon.toc"
	FileName       string                  // "EveryAddon.toc" in "/path/to/addon-dir/EveryAddon/EveryAddon.toc". new in 8.0
	GameTrackIDSet mapset.Set[GameTrackID] // a single set derived from the filename and interface versions
}

var _ core.ItemInfo = (*TOC)(nil)

func NewTOC() TOC {
	return TOC{
		GameTrackIDSet:                 mapset.NewSet[GameTrackID](),
		InterfaceVersionSet:            mapset.NewSet[int](),
		SourceMapList:                  []SourceMap{},
		InterfaceVersionGameTrackIDSet: mapset.NewSet[GameTrackID](),
	}
}

func (t TOC) ItemHasChildren() core.ITEM_CHILDREN_LOAD {
	// a toc file doesn't have any semantically significant children.
	// I imagine if I implement an explode() function in the future then a .toc file could give rise to:
	// access and modification dates, file size integer, text blob, comments, etc
	return core.ITEM_CHILDREN_LOAD_FALSE
}

func (t TOC) ItemChildren(_ *core.App) []core.Result {
	return nil
}

func (t TOC) ItemKeys() []string {
	return []string{
		core.ITEM_FIELD_NAME,
		core.ITEM_FIELD_DESC,
		core.ITEM_FIELD_URL,
		"installed-version",
		"game-version",
		"ignored",
	}
}

func (t TOC) ItemMap() map[string]string {
	// todo: shift this into TOC{} proper
	game_version_list := []string{}
	for _, iv := range t.InterfaceVersionSet.ToSlice() {
		gv, err := InterfaceVersionToGameVersion(iv)
		if err == nil {
			game_version_list = append(game_version_list, gv)
		}
	}
	slices.Sort(game_version_list)
	game_version_str := strings.Join(game_version_list, ", ")

	return map[string]string{
		core.ITEM_FIELD_NAME: t.FileName,
		core.ITEM_FIELD_DESC: t.Notes,
		core.ITEM_FIELD_URL:  t.URL,
		"installed-version":  t.InstalledVersion,
		"game-version":       game_version_str,
		"ignored":            fmt.Sprintf("%v", t.Ignored),
	}
}

// returns the paths of the .toc files in the given `addon_path`.
// returns an error when the directory cannot be read or is empty.
// a directory with files but no .toc files is not an error, the list is just empty.
func find_toc_files(addon_path PathToAddon) ([]PathToFile, error) {
	empty_response := []PathToFile{}

	file_list, err := core.ListFiles(addon_path)
	if err != nil {
		return empty_response, err
	}

	if len(file_list) == 0 {
		return empty_response, fmt.Errorf("addon directory is empty: %s", addon_path)
	}

	path_list := []PathToFile{}
	for _, file_path := range file_list {
		ext := filepath.Ext(file_path)
		if ext == ".toc" {
			path_list = append(path_list, file_path)
		}
	}
	return path_list, nil
}

// returns the key+vals of the given `toc_contents`, lowercased.
// the contents are made valid UTF-8 first: each run of invalid bytes becomes one U+FFFD.
// only '##' comment rows carry data. a '# ##' row is a commented-out value and its key
// is prefixed with a '#' to keep it distinct.
// rows without a value are skipped.
// clj: `toc.clj/parse-toc-file`
func parse_toc_file(toc_contents string) map[string]string {
	toc_contents = strings.ToValidUTF8(toc_contents, "\uFFFD")
	is_comment := func(row string) bool {
		return strings.HasPrefix(row, "##")
	}
	is_comment_comment := func(row string) bool {
		return strings.HasPrefix(row, "# ##")
	}
	is_interesting := func(row string) bool {
		return is_comment(row) || is_comment_comment(row)
	}

	parse_row := func(row string) (string, string, error) {
		bits := strings.SplitN(row, ":", 2) // "##Interface: 70300" => ["##Interface" " 70300"]
		key := bits[0]
		if len(bits) == 1 {
			return "", "", fmt.Errorf("row has no value: %s", row)
		}

		val := bits[1]
		val = strings.TrimSpace(val)
		if val == "" {
			return "", "", fmt.Errorf("row has no value: %s", row)
		}

		if is_comment_comment(row) {
			// handles "# ##Interface" as well as "# ## Interface"
			key = "#" + strings.ToLower(strings.TrimLeft(key, "# ")) // "# ## Title" => "#title"
		} else {
			// handles "##Interface" as well as "## Interface"
			key = strings.ToLower(strings.TrimLeft(key, "# ")) // "# ## Title" => "title"
		}

		return key, val, nil
	}

	row_list := strings.Split(strings.ReplaceAll(toc_contents, "\r\n", "\n"), "\n")
	key_vals := map[string]string{}
	for _, row := range row_list {
		if is_interesting(row) {
			key, val, err := parse_row(row)
			if err != nil {
				slog.Debug("skipping row", "error", err)
				continue
			}
			key_vals[key] = val
		}
	}

	return key_vals
}

var NUMERIC_REGEX = regexp.MustCompile(`^\d+$`)

// returns the interface versions in a comma separated `Interface` value.
// whitespace, empty items and duplicates are ignored, as are items that are not numbers.
// "110002, 40400,, 11503," => {110002, 40400, 11503}
// clj: `toc.clj/parse-interface-value`
func parse_interface_value(val string) mapset.Set[int] {
	interface_version_set := mapset.NewSet[int]()
	for bit := range strings.SplitSeq(val, ",") {
		bit = strings.TrimSpace(bit)
		if bit == "" {
			continue
		}
		if !NUMERIC_REGEX.MatchString(bit) {
			slog.Debug("ignoring interface version that is not a number", "interface-version", bit)
			continue
		}
		bit_int, err := core.StringToInt(bit)
		if err != nil {
			continue
		}
		interface_version_set.Add(bit_int)
	}
	return interface_version_set
}

func slugify(str string) string {
	return slug.Make(str)
}

var TRAILING_VERSION_REGEX = regexp.MustCompile(` v?[\d\.]+$`)

// strips any trailing version information from a string.
// "Some Title" => "Some Title", "Some Title 1.2.3" => "Some Title", "Some Title v1.2.3" => "Some Title"
func rm_trailing_version(title string) string {
	return TRAILING_VERSION_REGEX.ReplaceAllString(title, "")
}

// returns the given `title` as a curseforge-style slug.
// for example: "AdiBags v1.2.3" => "adibags".
func normalise_toc_title(title string) string {
	return slugify(rm_trailing_version(strings.ToLower(title)))
}

// ^                Start of the string
// (?i)             Case-insensitive matching
// (.+?)            Capture the base name (lazily)
// (?:              Open a non-capturing group
// [\-_]{1}         Match either '-' or '_' exactly once
// (Mainline|Classic|Vanilla|TBC|BCC|Wrath){1}  Capture game track (case insensitive), single instance
// )?               Close the non-capturing group, making it optional (zero or one match)
// \.toc$           Ends with .toc
// var game_track_regex = regexp.MustCompile(`^(?i)(.+?)(?:[\-_]{1}(Mainline|Classic|Vanilla|TBC|BCC|Wrath){1})?\.toc$`)
var game_track_regex = regexp.MustCompile(`^(?i)(.+?)(?:[\-_]{1}(.+))?\.toc$`)

// returns a `TOC` derived from the raw key+vals `kvs` of the .toc file at `file_path`.
// the game tracks are the union of those guessed from the file name and those implied by
// the interface versions.
// an addon with an unrendered 'Version' field is marked ignored: the .toc file was
// packaged wrongly and its version cannot be trusted.
// a missing 'Title' is not fatal, the directory name is used and marked with a ' *'.
// clj: `toc.clj/parse-addon-toc`
func coerce_toc_data(kvs map[string]string, file_path PathToFile) TOC {

	toc := NewTOC()

	// ---

	addon_dir := filepath.Base(filepath.Dir(file_path)) // "/path/to/Addon/Foo.toc" => "Addon"
	file_name := filepath.Base(file_path)               // "/path/to/Addon/Foo.toc" => "Foo.toc"

	// todo: remove the dirname from the toc file as it may interfere with the regex.
	// for example: 'LittleWigs_Classic' *could* have (but doesn't) 'LittleWigs_Classic_Classic.toc'.
	// it does 'LittleWigs_Classic_Vanilla.toc' instead
	// then, account for misnamed toc files ...

	// ["EveryAddon.toc","EveryAddon",""]
	// ["EveryAddon_TBC.toc","EveryAddon","TBC"]
	// ["EveryAddon_Foo.toc","AdiBags","Foo"]
	game_track_id := ""
	matches := game_track_regex.FindStringSubmatch(file_name)
	if len(matches) == 3 && matches[2] != "" {
		game_track_id = GuessGameTrack(strings.ToLower(matches[2]))
	}

	toc.URL = (&url.URL{Scheme: "file", Path: file_path}).String() // "file:///path/to/addon/dir/AdiBags/AdiBags_TBC.toc"
	toc.FileName = file_name                                       // "AdiBags_TBC.toc"
	toc.DirName = addon_dir                                        // "AdiBags" in "/path/to/addon/dir/Adibags/AdiBags_TBC.toc"
	toc.FileNameGameTrackID = game_track_id                        // "classic-tbc" guessed from "AdiBags_TBC.toc"

	// ---

	title, has_title := kvs["title"]
	if !has_title {
		slog.Warn("addon with no 'Title' value found", "dir-name", toc.DirName, "toc-file", toc.FileName, "kvs", kvs)
	}
	toc.Title = title // preserve the original title, even if it's missing

	toc.Label = toc.DirName + " *" // "EveryAddon *"
	if has_title {
		toc.Label = rm_trailing_version(RemoveEscapeSequences(title)) // "|cff1784d1Grid 2|r" => "Grid"
	}

	// originally used to create a match in the catalogue
	// "AdiBags" => "adibags", "AdiBags *" => "adibags", "AdiBags v1.2.3" => "adibags"
	toc.Name = normalise_toc_title(toc.Label)

	source_map_list := []SourceMap{}
	x_wowi_id, has_x_wowi_id := kvs["x-wowi-id"]
	if has_x_wowi_id && valid_source_id(SOURCE_WOWI, x_wowi_id) != nil {
		slog.Debug("ignoring invalid 'X-WoWI-ID'", "dir-name", toc.DirName, "x-wowi-id", x_wowi_id)
		has_x_wowi_id = false
	}
	if has_x_wowi_id {
		wowi_source := SourceMap{Source: SOURCE_WOWI, SourceID: FlexString(x_wowi_id)}
		source_map_list = append(source_map_list, wowi_source)
	}

	// 'X-Github' wins over 'X-Website' when both name a github repository
	for _, key := range []string{"x-github", "x-website"} {
		if source_id, ok := github_source_id_from_url(kvs[key]); ok {
			source_map_list = append(source_map_list, SourceMap{Source: SOURCE_GITHUB, SourceID: FlexString(source_id)})
			break
		}
	}

	toc.SourceMapList = source_map_list

	version, has_version := kvs["version"]
	if version == "" {
		slog.Debug("TOC file missing 'Version'", "dir-name", toc.DirName, "file-name", toc.FileName)
	}
	toc.InstalledVersion = version

	// indications from the toc data that the addon should be ignored
	ignore_flag := false
	if has_version {
		if strings.Contains(version, "@project-version@") {
			slog.Debug("ignoring addon, 'Version' field in .toc file is unrendered", "dir-name", toc.DirName, "file-name", toc.FileName)
			ignore_flag = true
		}
	}
	toc.Ignored = ignore_flag

	// a commented-out interface value, '# ## Interface: 11302', usually serves another game
	// track from the same .toc file
	toc.InterfaceVersionSet = parse_interface_value(kvs["interface"]).Union(parse_interface_value(kvs["#interface"]))

	for _, iv := range toc.InterfaceVersionSet.ToSlice() {
		game_track, err := InterfaceVersionToGameTrack(iv)
		if err == nil && game_track != "" {
			toc.InterfaceVersionGameTrackIDSet.Add(game_track)
		}
	}

	notes, has_notes := kvs["notes"]
	if !has_notes {
		desc, has_desc := kvs["description"]
		if has_desc {
			notes = desc
		}
	}
	toc.Notes = notes

	// ---

	// create a single set of all of the gametracks found for this .toc file
	toc.GameTrackIDSet = toc.InterfaceVersionGameTrackIDSet.Clone()
	if toc.FileNameGameTrackID != "" {
		toc.GameTrackIDSet.Add(toc.FileNameGameTrackID)
	}

	// dropped from v7:
	// - `supported-game-tracks`, now derived per-addon once all .toc files are known.
	// - `dirsize`, calculated elsewhere.
	// - source preference. v7 preferred tukui over wowi over github; github needs
	//   authenticated API calls to be useful, so all sources are kept and chosen later.

	// todo: validation as a separate step.

	return toc
}

// reads the contents of a *single* .toc file, returning a map of key+vals
func ReadAddonTOCFile(toc_path PathToFile) (map[string]string, error) {
	empty_map := map[string]string{}
	toc_data, err := core.SlurpBytesUTF8(toc_path)
	if err != nil {
		return empty_map, err
	}
	return parse_toc_file(string(toc_data)), nil
}

// returns the .toc file at `toc_path` as a populated `TOC`.
// returns an error when the file cannot be read. a file that parses to nothing yields an
// empty `TOC`, not an error.
func ParseTOCFile(toc_path PathToFile) (TOC, error) {
	empty_result := TOC{}
	keyvals_map, err := ReadAddonTOCFile(toc_path)
	if err != nil {
		return empty_result, err
	}
	return coerce_toc_data(keyvals_map, toc_path), nil
}

// parses every .toc file in the given `addon_path`, keyed by file name.
// a .toc file that fails to parse is logged and skipped, it does not fail the others.
// returns an error when the directory cannot be read or holds no .toc files.
// clj: `toc.clj/parse-addon-toc-guard`
func ParseAllAddonTocFiles(addon_path PathToAddon) (map[FileName]TOC, error) {
	idx := map[FileName]TOC{} // {"EveryAddon.toc": TOC{...}, ...}

	toc_path_list, err := find_toc_files(addon_path)
	if err != nil {
		return idx, fmt.Errorf("failed to parse .toc files: %w", err)
	}

	if len(toc_path_list) == 0 {
		return idx, fmt.Errorf("failed to find .toc files: %s", addon_path)
	}

	for _, toc_path := range toc_path_list {
		toc, err := ParseTOCFile(toc_path)
		if err != nil {
			slog.Warn("failed to parse .toc file, skipping", "path", toc_path, "error", err)
			continue
		}
		idx[toc.FileName] = toc // {"EveryAddon.toc": TOC{...}, ...}
	}

	return idx, nil
}
