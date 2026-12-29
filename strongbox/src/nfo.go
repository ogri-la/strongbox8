package strongbox

import (
	"bw/core"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	mapset "github.com/deckarep/golang-set/v3"
)

// --- NFO
// strongbox curated data about an addon or group of addons.
// created when an addon is installed through strongbox.
// derived from toc, catalogue, per-addon user preferences, etc.
// lives in .strongbox.json files in the addon's root.
//
// the file is written so strongbox 7 can read it: a single JSON object when one addon owns
// the directory, a JSON array only when several addons share it.

type NFO struct {
	InstalledVersion     string      `json:"installed-version,omitempty"`
	Name                 string      `json:"name,omitempty"`
	GroupID              string      `json:"group-id"`
	Primary              bool        `json:"primary?"`
	Source               Source      `json:"source,omitempty"`
	InstalledGameTrackID GameTrackID `json:"installed-game-track,omitempty"`
	SourceID             FlexString  `json:"source-id,omitempty"` // ints become strings, new in v8
	SourceMapList        []SourceMap `json:"source-map-list,omitempty"`
	Ignored              *bool       `json:"ignore?,omitempty"` // null means the user hasn't explicitly ignored or explicitly un-ignored it
	PinnedVersion        string      `json:"pinned-version,omitempty"`

	// read from a legacy-host object, naming a host that no longer exists. only its
	// grouping data and flags are used, and it is written as a grouping-only object.
	Legacy bool `json:"-"`
}

func NewNFO() NFO {
	return NFO{
		SourceMapList: []SourceMap{},
		Ignored:       nil,
	}
}

// returns `true` when the nfo has no group ID.
// every nfo describing an addon has one, so an nfo without one is unusable.
func (n NFO) IsEmpty() bool {
	return n.GroupID == ""
}

// the contents of an nfo file: a sum type, exactly one of its two fields is set.
// a stack, not a set: the order of addons sharing a directory matters, the last one
// installed describes it.
type NFOFile struct {
	Stack      []NFO // the addons owning the directory, oldest first
	IgnoreFlag *bool // an ignore-only file, `{"ignore?": true}`, for a directory no addon owns
}

// returns `true` when the file holds nothing and should not exist.
func (f NFOFile) IsEmpty() bool {
	return len(f.Stack) == 0 && f.IgnoreFlag == nil
}

// returns the nfo describing the directory, the most recently installed, and `true`, or
// an empty nfo and `false` when no addon owns the directory.
func (f NFOFile) Top() (NFO, bool) {
	if len(f.Stack) == 0 {
		return NFO{}, false
	}
	return f.Stack[len(f.Stack)-1], true
}

// returns the explicit ignore flag: the ignore-only file's, else the top nfo's, else nil
// when the user has neither ignored nor un-ignored the directory.
func (f NFOFile) Ignored() *bool {
	if f.IgnoreFlag != nil {
		return f.IgnoreFlag
	}
	if top, ok := f.Top(); ok {
		return top.Ignored
	}
	return nil
}

// returns `true` when more than one addon shares the directory.
func (f NFOFile) IsMutualDependency() bool {
	return len(f.Stack) > 1
}

// returns the path to the nfo file within the given `addon_dir`.
func nfo_path(addon_dir PathToAddon) string {
	return filepath.Join(addon_dir, NFO_FILENAME) // "/path/to/addon-dir/Addon/.strongbox.json
}

// returns the VCS directory found if given path contains a VCS directory,
// otherwise an empty string.
func version_control(addon_dir PathToAddon) (string, error) {
	path_list, err := core.DirList(addon_dir)
	if err != nil {
		return "", err
	}
	for _, path := range path_list {
		dirname := filepath.Base(path)
		if VCS_DIR_SET.Contains(dirname) {
			return dirname, nil
		}
	}
	return "", nil
}

// returns `true` when the given `addon_dir` holds a VCS directory.
// an unreadable directory is treated as `false`.
func version_controlled(addon_dir PathToAddon) bool {
	vcs, err := version_control(addon_dir)
	if err != nil {
		return false
	}
	return vcs != ""
}

// error text may be shown to the user, who knows nfo data as "metadata".
var ErrNFODNE = errors.New("metadata file does not exist")
var ErrNFOInvalid = errors.New("metadata is invalid")

// a strongbox 7 source ID on a host that no longer exists: an integer.
var legacy_source_id_regex = regexp.MustCompile(`^-?[0-9]{1,10}$`)

// returns nil when `sm` names a supported host with a valid source ID, or a host that no
// longer exists with an integer source ID.
func valid_source_map(sm SourceMap) error {
	if DISABLED_HOSTS.Contains(sm.Source) {
		if !legacy_source_id_regex.MatchString(string(sm.SourceID)) {
			return fmt.Errorf("%w: %s source ID %q", ErrInvalidInput, sm.Source, sm.SourceID)
		}
		return nil
	}
	return valid_source_id(sm.Source, string(sm.SourceID))
}

// returns nil when the values of `nfo` meet the rules for nfo data, read or written:
// lengths, no control characters, known game tracks and source ID grammars.
// the shape, which keys are set, is checked by the schemas in `specs.go`.
func nfo_field_errors(nfo NFO) error {
	if nfo.GroupID == "" {
		return errors.New("no group ID")
	}
	text_rules := []struct {
		key string
		val string
		max int
	}{
		{"group-id", nfo.GroupID, 1024},
		{"name", nfo.Name, 128},
		{"installed-version", nfo.InstalledVersion, 128},
		{"pinned-version", nfo.PinnedVersion, 128},
	}
	for _, rule := range text_rules {
		if err := valid_text(rule.val, rule.max, false); err != nil {
			return fmt.Errorf("%s: %w", rule.key, err)
		}
	}
	if nfo.InstalledGameTrackID != "" && !ALL_GAME_TRACKS.Contains(nfo.InstalledGameTrackID) {
		return fmt.Errorf("unknown installed game track: %s", nfo.InstalledGameTrackID)
	}
	if nfo.Source != "" {
		if err := valid_source_map(SourceMap{Source: nfo.Source, SourceID: nfo.SourceID}); err != nil {
			return err
		}
	}
	for _, sm := range nfo.SourceMapList {
		if err := valid_source_map(sm); err != nil {
			return fmt.Errorf("source-map-list: %w", err)
		}
	}
	return nil
}

// returns `nfo` without source map entries for hosts that no longer exist.
func nfo_without_legacy_source_maps(nfo NFO) NFO {
	nfo.SourceMapList = slices.DeleteFunc(slices.Clone(nfo.SourceMapList), func(sm SourceMap) bool {
		return DISABLED_HOSTS.Contains(sm.Source)
	})
	return nfo
}

// the keys an nfo object and a source map may have, as strongbox writes them.
var (
	nfo_key_set        = mapset.NewSet("installed-version", "name", "group-id", "primary?", "source", "installed-game-track", "source-id", "source-map-list", "ignore?", "pinned-version")
	source_map_key_set = mapset.NewSet("source", "source-id")
)

// returns an error when `raw` is not a JSON object, or has a key that is not in
// `allowed`, or has a key twice. keys are compared exactly: `encoding/json` alone would
// accept "Source" for "source" and keep the last of two "source" keys.
func check_object_keys(raw []byte, allowed mapset.Set[string]) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	tok, err := decoder.Token()
	if err != nil {
		return err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return errors.New("not an object")
	}
	seen := map[string]bool{}
	for decoder.More() {
		tok, err := decoder.Token()
		if err != nil {
			return err
		}
		key, _ := tok.(string)
		switch {
		case !allowed.Contains(key):
			return fmt.Errorf("unknown key %q", key)
		case seen[key]:
			return fmt.Errorf("key %q appears twice", key)
		}
		seen[key] = true
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			return err
		}
	}
	return nil
}

// returns an error when the nfo object `raw`, or a source map in it, has a key that is not
// in its shape or has a key twice.
func check_nfo_keys(raw []byte) error {
	if err := check_object_keys(raw, nfo_key_set); err != nil {
		return err
	}
	fields := struct {
		SourceMapList []json.RawMessage `json:"source-map-list"`
	}{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, sm := range fields.SourceMapList {
		if err := check_object_keys(sm, source_map_key_set); err != nil {
			return fmt.Errorf("source-map-list: %w", err)
		}
	}
	return nil
}

// returns the nfo object in `raw`, or an error when it has a key no nfo shape has, or
// matches none of the nfo shapes: full, grouping-only or legacy-host.
// the values are checked with the rules used to write nfo data.
func parse_nfo_object(raw []byte) (NFO, error) {
	if err := check_nfo_keys(raw); err != nil {
		return NFO{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	nfo := NFO{}
	if err := decoder.Decode(&nfo); err != nil {
		return NFO{}, err
	}
	if err := nfo_field_errors(nfo); err != nil {
		return NFO{}, err
	}
	// strongbox 7 could install under a compound game track, preferring its first
	switch nfo.InstalledGameTrackID {
	case GAMETRACK_RETAIL_CLASSIC:
		nfo.InstalledGameTrackID = GAMETRACK_RETAIL
	case GAMETRACK_CLASSIC_RETAIL:
		nfo.InstalledGameTrackID = GAMETRACK_CLASSIC
	}
	if DISABLED_HOSTS.Contains(nfo.Source) {
		if issues := _nfo_legacy_schema.Validate(&nfo); issues != nil {
			return NFO{}, fmt.Errorf("not metadata from a host that no longer exists: %s", format_zog_issues(issues))
		}
		nfo.Legacy = true
		return nfo_without_legacy_source_maps(nfo), nil
	}
	nfo = nfo_with_source_map_list(nfo_without_legacy_source_maps(nfo))
	if issues := nfo.Valid(); issues != nil {
		return NFO{}, errors.New(format_zog_issues(issues))
	}
	return nfo, nil
}

// returns `nfo` with a source map list, built from its source, when it has none.
// strongbox 7 'v1' nfo data predates source map lists.
func nfo_with_source_map_list(nfo NFO) NFO {
	if nfo.Source != "" && len(nfo.SourceMapList) == 0 {
		nfo.SourceMapList = []SourceMap{{Source: nfo.Source, SourceID: nfo.SourceID}}
	}
	return nfo
}

// returns the nfo file described by the file contents `b`.
// returns an error wrapping `ErrNFOInvalid` when `b` matches none of the nfo shapes: an
// array of nfo objects, a single nfo object, or an object holding only `ignore?`.
func parse_nfo_file(b []byte) (NFOFile, error) {
	b = bytes.TrimSpace(b)
	invalid := func(reason string) (NFOFile, error) {
		return NFOFile{}, fmt.Errorf("%w: %s", ErrNFOInvalid, reason)
	}

	if len(b) > 0 && b[0] == '[' {
		raw_list := []json.RawMessage{}
		if err := json.Unmarshal(b, &raw_list); err != nil {
			return invalid(err.Error())
		}
		if len(raw_list) == 0 {
			return invalid("empty list")
		}
		nfo_list := []NFO{}
		for i, raw := range raw_list {
			nfo, err := parse_nfo_object(raw)
			if err != nil {
				return invalid(fmt.Sprintf("entry %d: %s", i+1, err))
			}
			nfo_list = append(nfo_list, nfo)
		}
		return NFOFile{Stack: nfo_list}, nil
	}

	key_map := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &key_map); err != nil {
		return invalid(err.Error())
	}

	// an ignore-only file
	if raw, present := key_map["ignore?"]; present && len(key_map) == 1 {
		if err := check_object_keys(b, mapset.NewSet("ignore?")); err != nil {
			return invalid(err.Error())
		}
		flag := false
		if err := json.Unmarshal(raw, &flag); err != nil || string(bytes.TrimSpace(raw)) == "null" {
			return invalid("'ignore?' is not a boolean")
		}
		return NFOFile{IgnoreFlag: &flag}, nil
	}

	nfo, err := parse_nfo_object(b)
	if err != nil {
		return invalid(err.Error())
	}
	return NFOFile{Stack: []NFO{nfo}}, nil
}

// reads the nfo file in the given `addon_dir`.
// returns `ErrNFODNE` when the file does not exist, and an error wrapping `ErrNFOInvalid`
// when its contents are not nfo data. an invalid file is never deleted.
// panics if `addon_dir` is the path of the nfo file rather than the directory holding it.
func read_nfo_file(addon_dir PathToAddon) (NFOFile, error) {
	if strings.HasSuffix(addon_dir, NFO_FILENAME) {
		slog.Error("given addon dir is the path of an nfo (metadata) file, not a directory", "addon-dir", addon_dir)
		panic("programming error")
	}

	path := nfo_path(addon_dir)
	if !core.FileExists(path) {
		return NFOFile{}, ErrNFODNE
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return NFOFile{}, err
	}
	f, err := parse_nfo_file(b)
	if err != nil {
		return NFOFile{}, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// returns `nfo` as a grouping-only object when it is a legacy-host object, keeping its
// group ID and flags. strongbox never writes a legacy-host object.
func nfo_migrate_legacy(nfo NFO) NFO {
	if !nfo.Legacy {
		return nfo
	}
	return NFO{GroupID: nfo.GroupID, Primary: nfo.Primary, Ignored: nfo.Ignored, PinnedVersion: nfo.PinnedVersion}
}

// returns the bytes to write for the nfo file `f`: a single object for one owner, an array
// for several, an object holding only `ignore?` for an ignore-only file.
// legacy-host objects are written as grouping-only objects.
// returns an error when any nfo is invalid, or `f` is empty.
func marshal_nfo_file(f NFOFile) ([]byte, error) {
	if f.IsEmpty() {
		return nil, errors.New("metadata is empty")
	}
	if len(f.Stack) == 0 {
		return json.Marshal(map[string]bool{"ignore?": *f.IgnoreFlag})
	}
	f.Stack = slices.Clone(f.Stack)
	for i, nfo := range f.Stack {
		f.Stack[i] = nfo_migrate_legacy(nfo)
	}
	for _, nfo := range f.Stack {
		if issues := nfo.Valid(); issues != nil {
			return nil, fmt.Errorf("%w: %s", ErrNFOInvalid, format_zog_issues(issues))
		}
	}
	if len(f.Stack) == 1 {
		return json.Marshal(f.Stack[0])
	}
	return json.Marshal(f.Stack)
}

// writes the nfo file `f` into `addon_dir`, atomically, or deletes the nfo file when `f`
// is empty.
// invalid nfo data is never written: it is a program error, logged at ERROR.
func write_nfo_file(addon_dir PathToAddon, f NFOFile) error {
	path := nfo_path(addon_dir)
	if f.IsEmpty() {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to remove empty metadata file: %w", err)
		}
		return nil
	}
	b, err := marshal_nfo_file(f)
	if err != nil {
		slog.Error("refusing to write invalid nfo (metadata) file, this is a program error, please report it", "path", path, "error", err)
		return fmt.Errorf("refusing to write metadata: %w", err)
	}
	return write_atomic(path, b)
}

// --- pure edits to nfo files

// returns `f` with `nfo` installed on top, replacing any entry with the same group ID.
// an ignore-only flag is dropped, the new nfo carries the addon's flags.
// the returned message tells the user when another addon's directory was taken over,
// empty otherwise.
func nfo_file_add(f NFOFile, nfo NFO, dir_name string) (NFOFile, string) {
	user_msg := ""
	if top, ok := f.Top(); ok && top.GroupID != nfo.GroupID {
		nom := func(n NFO) string {
			if n.Name != "" {
				return n.Name
			}
			return n.GroupID
		}
		version := func(n NFO) string {
			if n.InstalledVersion != "" {
				return fmt.Sprintf(" (%s)", n.InstalledVersion)
			}
			return ""
		}
		// '"everyotheraddon" (5.6.7) replaced directory "EveryAddon-BundledAddon" of addon "everyaddon" (0.1.2)'
		user_msg = fmt.Sprintf(`"%s"%s replaced directory "%s" of addon "%s"%s`,
			nom(nfo), version(nfo), dir_name, nom(top), version(top))
	}

	stack := slices.DeleteFunc(slices.Clone(f.Stack), func(n NFO) bool { return n.GroupID == nfo.GroupID })
	return NFOFile{Stack: append(stack, nfo)}, user_msg
}

// returns `f` without the entry for `group_id`.
func nfo_file_rm(f NFOFile, group_id string) NFOFile {
	stack := slices.DeleteFunc(slices.Clone(f.Stack), func(n NFO) bool { return n.GroupID == group_id })
	if len(stack) == 0 {
		stack = nil
	}
	return NFOFile{Stack: stack, IgnoreFlag: f.IgnoreFlag}
}

// returns `f` with the top nfo changed by `fn`.
// `f` is returned unchanged when no addon owns the directory.
func nfo_file_update_top(f NFOFile, fn func(NFO) NFO) NFOFile {
	if len(f.Stack) == 0 {
		return f
	}
	stack := slices.Clone(f.Stack)
	stack[len(stack)-1] = fn(stack[len(stack)-1])
	return NFOFile{Stack: stack}
}

// returns `f` with the directory explicitly ignored.
// a directory no addon owns gets an ignore-only file.
// `implicit` is whether the directory would be ignored anyway, being under version
// control or holding an unrendered version: an explicit 'not ignored' flag on such a
// directory is removed rather than flipped, so it reverts to being implicitly ignored.
// clj: `nfo/ignore!`, `update-nfo-data-with-ignore-flags`
func nfo_file_ignore(f NFOFile, implicit bool) NFOFile {
	if len(f.Stack) == 0 {
		if implicit && f.IgnoreFlag != nil && !*f.IgnoreFlag {
			return NFOFile{}
		}
		return NFOFile{IgnoreFlag: new(true)}
	}
	return nfo_file_update_top(f, func(n NFO) NFO {
		n.Ignored = new(true)
		return n
	})
}

// returns `f` with the directory no longer ignored.
// when the directory would be ignored anyway, `implicit`, an explicit 'not ignored' flag
// is written, otherwise the flag is removed. an ignore-only file left with no flag is
// empty and should be deleted.
// clj: `addon/clear-ignore!`, `nfo/stop-ignoring!`, `nfo/clear-ignore!`
func nfo_file_stop_ignoring(f NFOFile, implicit bool) NFOFile {
	if len(f.Stack) == 0 {
		if implicit {
			return NFOFile{IgnoreFlag: new(false)}
		}
		return NFOFile{}
	}
	return nfo_file_update_top(f, func(n NFO) NFO {
		if implicit {
			n.Ignored = new(false)
		} else {
			n.Ignored = nil
		}
		return n
	})
}

// returns `f` with the top nfo pinned to `version`, or unpinned when `version` is empty.
// clj: `nfo/pin!`, `nfo/unpin!`
func nfo_file_pin(f NFOFile, version string) NFOFile {
	return nfo_file_update_top(f, func(n NFO) NFO {
		n.PinnedVersion = version
		return n
	})
}

// returns the nfo to preserve on disk for the given addon `a`, typically written just
// after the addon has been unzipped.
// `is_primary` marks this directory as the addon's main one when an addon spans several.
// a complete nfo needs a source, a source ID and a source update. without all three the
// result is a 'just grouped' nfo, carrying only enough to group related directories.
// panics if `a` has no nfo or no group ID.
func derive_nfo(a Addon, is_primary bool) NFO {
	if a.NFO == nil || a.NFO.GroupID == "" {
		slog.Error("`derive_nfo` *must* be given an Addon with nfo (metadata) that has a group ID")
		panic("programming error")
	}

	nfo := NFO{}

	// groups all of an addon's directories together
	nfo.GroupID = a.NFO.GroupID

	// if addon is one of multiple addons, is this addon considered the 'primary' one?
	nfo.Primary = is_primary

	// users can set this in the nfo file manually or
	// it can be drived later in the process by examining the addon's toc file and/or subdirs, or
	// it may be present when upgrading an existing nfo file and should be preserved
	nfo.Ignored = a.Ignored

	nfo.PinnedVersion = a.PinnedVersion

	if a.Source == "" || a.SourceID == "" || a.SourceUpdate == nil {
		// any one of these conditions means we can't generate a complete NFO file - we're missing vital data.
		// our next best bet is a 'just grouped' nfo file that contains just enough information to group related addons together.

	} else {
		// where the addon came from and how it was identified
		nfo.Source = a.Source
		nfo.SourceID = FlexString(a.SourceID)

		nfo.InstalledVersion = a.SourceUpdate.Version

		// used to filter available updates.
		// also, knowing the regime the addon was installed under allows us to export and later re-import the correct version.
		nfo.InstalledGameTrackID = installed_game_track(a)

		// normalised name.
		// once used to match to online addon (we now use source+source-id)
		nfo.Name = a.Name

		// record the origin and it's ID so we can switch back to it later if other sources present themselves.
		nfo.SourceMapList = source_map_list_for_nfo(a)
	}

	return nfo
}

// returns the game track an addon is being installed under: the addons dir's game track
// when the chosen update supports it, otherwise the update's most preferred game track,
// which happens in a relaxed addons dir.
func installed_game_track(a Addon) GameTrackID {
	if a.SourceUpdate == nil || a.SourceUpdate.GameTrackIDSet == nil || a.SourceUpdate.GameTrackIDSet.Contains(a.AddonsDir.GameTrackID) {
		return a.AddonsDir.GameTrackID
	}
	for _, gt := range GAMETRACK_PREF_MAP[a.AddonsDir.GameTrackID] {
		if a.SourceUpdate.GameTrackIDSet.Contains(gt) {
			return gt
		}
	}
	return a.AddonsDir.GameTrackID
}

// returns the source map list to record for `a`: its current source first, then any other
// sources it is known by, without duplicates or dead hosts.
func source_map_list_for_nfo(a Addon) []SourceMap {
	current := SourceMap{Source: a.Source, SourceID: FlexString(a.SourceID)}
	sml := []SourceMap{current}
	for _, sm := range a.SourceMapList {
		if sm != current && SUPPORTED_HOSTS.Contains(sm.Source) && !slices.Contains(sml, sm) {
			sml = append(sml, sm)
		}
	}
	return sml
}

// returns `true` when `nfo` has a pinned version.
func nfo_pinned(nfo NFO) bool {
	return nfo.PinnedVersion != ""
}
