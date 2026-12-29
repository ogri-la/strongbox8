// a World of Warcraft addon manager, written as a `bw` provider.
// addons are installed into an 'addons dir', identified against a 'catalogue' of known
// addons and updated from a 'source' host such as Github or WoWInterface.
// each installed addon carries a `.strongbox.json` 'nfo' file recording where it came from.
package strongbox

import (
	"bw/core"
	"encoding/json"
	"time"

	mapset "github.com/deckarep/golang-set/v3"
)

// common types and constants.
// the Clojure implementation split these across `constants.clj` and `specs.clj`.

const MASCOT = "ᕙ[°▿°]ᕗ"

// the running strongbox version. set at build time with
// `-ldflags "-X strongbox/src.VERSION=8.0.0"`.
var VERSION = "8.0.0-unreleased"

const PROJECT_URL = "https://github.com/ogri-la/strongbox"

// returns the date WoW Classic went live.
// used to guess possible game tracks when a release's track is ambiguous:
// addon development may predate this, so an older release can't be Classic.
// - https://warcraft.wiki.gg/wiki/Public_client_builds
// - https://worldofwarcraft.com/en-us/news/22990080/mark-your-calendars-wow-classic-launch-and-testing-schedule
func WOWClassicReleaseDate() time.Time {
	return time.Date(2019, 8, 26, 0, 0, 0, 0, time.UTC) // "2019-08-26T00:00:00Z"
}

const NFO_FILENAME = ".strongbox.json"

var VCS_DIR_SET = mapset.NewSet(".git", ".svn", ".hg")

// for converting fields that are either ints or strings to just strings.
// deprecated. all FlexString fields will become simple strings in the future.
// inspiration from here:
// - https://docs.bitnami.com/tutorials/dealing-with-json-with-non-homogeneous-types-in-go
type FlexString string

// reads a JSON string or a JSON int, storing either as a string.
// a JSON `null` changes nothing, as `encoding/json` does for its own types.
func (fi *FlexString) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	if b[0] != '"' {
		// we have an int (hopefully)
		var i int
		err := json.Unmarshal(b, &i)
		if err != nil {
			return err
		}
		*fi = FlexString(core.IntToString(i))
		return nil
	}
	var s string
	err := json.Unmarshal(b, &s)
	if err != nil {
		return err
	}
	*fi = FlexString(s)
	return nil
}

// just some aliases for readability
type PathToFile = string  // "/path/to/some/file.ext"
type PathToDir = string   // "/path/to/some/dir/"
type PathToAddon = string // "/path/to/addons-dir/Addon/"
type FileName = string    // "file.ext"
type URL = string         // "https://example.org/path/to/file#anchor?foo=bar&baz=bup"

type GameTrackID = string

const (
	GAMETRACK_RETAIL        GameTrackID = "retail"
	GAMETRACK_CLASSIC       GameTrackID = "classic"
	GAMETRACK_CLASSIC_TBC   GameTrackID = "classic-tbc"
	GAMETRACK_CLASSIC_WOTLK GameTrackID = "classic-wotlk"
	GAMETRACK_CLASSIC_CATA  GameTrackID = "classic-cata"
	GAMETRACK_CLASSIC_MISTS GameTrackID = "classic-mists"
	GAMETRACK_FOREVER       GameTrackID = "forever" // 'WoW: Forever', 'camelot', reports 1.60 to 1.99 interface versions

	// dead
	GAMETRACK_RETAIL_CLASSIC GameTrackID = "retail-classic"
	GAMETRACK_CLASSIC_RETAIL GameTrackID = "classic-retail"
)

// the supported game tracks plus the dead ones.
// use this to read data written by an earlier strongbox, which may still name a dead game
// track.
var ALL_GAME_TRACKS = mapset.NewSet(
	GAMETRACK_RETAIL,
	GAMETRACK_CLASSIC,
	GAMETRACK_CLASSIC_TBC,
	GAMETRACK_CLASSIC_WOTLK,
	GAMETRACK_CLASSIC_CATA,
	GAMETRACK_CLASSIC_MISTS,
	GAMETRACK_FOREVER,
	GAMETRACK_RETAIL_CLASSIC,
	GAMETRACK_CLASSIC_RETAIL,
)

// the game tracks a WoW installation can run today.
var SUPPORTED_GAME_TRACKS = mapset.NewSet(
	GAMETRACK_RETAIL,
	GAMETRACK_CLASSIC,
	GAMETRACK_CLASSIC_TBC,
	GAMETRACK_CLASSIC_WOTLK,
	GAMETRACK_CLASSIC_CATA,
	GAMETRACK_CLASSIC_MISTS,
	GAMETRACK_FOREVER,
)

var ALL_GAME_TRACKS_LIST = ALL_GAME_TRACKS.ToSlice()

var SUPPORTED_GAME_TRACKS_LIST = SUPPORTED_GAME_TRACKS.ToSlice()

// returns a copy of `SUPPORTED_GAME_TRACKS` that the caller may modify.
// a `mapset.Set` is mutable and `SUPPORTED_GAME_TRACKS` is package-level, so callers take
// a copy rather than the set itself.
func gametrack_set() mapset.Set[GameTrackID] {
	return SUPPORTED_GAME_TRACKS.Clone()
}

// the order to check game tracks in when matching is not strict.
// when an addon has no release for the wanted game track, the next-best tracks are the
// ones 'closest' to it, newest to oldest.
// for example, when a wotlk release is missing but cata, tbc and vanilla exist, this
// prefers cata, then tbc, then vanilla.
// forever only falls back to retail, and is never a fallback for anything else.
// clj: `constants.clj/game-track-priority-map`
var GAMETRACK_PREF_MAP = map[GameTrackID][]GameTrackID{
	GAMETRACK_RETAIL:        {GAMETRACK_RETAIL, GAMETRACK_CLASSIC, GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC_MISTS},
	GAMETRACK_CLASSIC:       {GAMETRACK_CLASSIC, GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC_MISTS, GAMETRACK_RETAIL},
	GAMETRACK_CLASSIC_TBC:   {GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC_MISTS, GAMETRACK_CLASSIC, GAMETRACK_RETAIL},
	GAMETRACK_CLASSIC_WOTLK: {GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC_MISTS, GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC, GAMETRACK_RETAIL},
	GAMETRACK_CLASSIC_CATA:  {GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC_MISTS, GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC, GAMETRACK_RETAIL},
	GAMETRACK_CLASSIC_MISTS: {GAMETRACK_CLASSIC_MISTS, GAMETRACK_CLASSIC_CATA, GAMETRACK_CLASSIC_WOTLK, GAMETRACK_CLASSIC_TBC, GAMETRACK_CLASSIC, GAMETRACK_RETAIL},
	GAMETRACK_FOREVER:       {GAMETRACK_FOREVER, GAMETRACK_RETAIL},
}

// mapping of known gametrack aliases to strongbox canonical version.
// includes the flavours used by `release.json` files and the catalogue builders.
var GAMETRACK_ALIAS_MAP = map[string]GameTrackID{
	GAMETRACK_RETAIL: GAMETRACK_RETAIL,
	"mainline":       GAMETRACK_RETAIL,

	GAMETRACK_CLASSIC: GAMETRACK_CLASSIC,
	"vanilla":         GAMETRACK_CLASSIC,

	GAMETRACK_CLASSIC_TBC: GAMETRACK_CLASSIC_TBC,
	"tbc":                 GAMETRACK_CLASSIC_TBC,
	"bcc":                 GAMETRACK_CLASSIC_TBC,

	GAMETRACK_CLASSIC_WOTLK: GAMETRACK_CLASSIC_WOTLK,
	"wrath":                 GAMETRACK_CLASSIC_WOTLK,
	"wotlk":                 GAMETRACK_CLASSIC_WOTLK,
	"wotlkc":                GAMETRACK_CLASSIC_WOTLK,

	GAMETRACK_CLASSIC_CATA: GAMETRACK_CLASSIC_CATA,
	"cata":                 GAMETRACK_CLASSIC_CATA,
	"cataclysm":            GAMETRACK_CLASSIC_CATA,

	GAMETRACK_CLASSIC_MISTS: GAMETRACK_CLASSIC_MISTS,
	"mists":                 GAMETRACK_CLASSIC_MISTS,
	"mop":                   GAMETRACK_CLASSIC_MISTS,

	GAMETRACK_FOREVER: GAMETRACK_FOREVER,
	"camelot":         GAMETRACK_FOREVER,
}

// deterministic, unique, IDs for finding strongbox data
const (
	ID_SETTINGS       = "strongbox settings"
	ID_STATS          = "statistics"
	ID_CATALOGUE      = "strongbox catalogue"
	ID_USER_CATALOGUE = "strongbox user catalogue"

	ID_SELECTED_CATALOGUE = "strongbox selected catalogue"
)

// namespaces for grouping common strongbox data
var (
	NS_CATALOGUE      = core.NS{Major: "strongbox", Minor: "catalogue", Type: ""}
	NS_CATALOGUE_LOC  = core.NS{Major: "strongbox", Minor: "catalogue", Type: "location"} // a catalogue location
	NS_CATALOGUE_USER = core.NS{Major: "strongbox", Minor: "catalogue", Type: "user"}     // the user catalogue

	NS_CATALOGUE_SELECTED = core.NS{Major: "strongbox", Minor: "catalogue", Type: "selected"} // the selected catalogue, uncombined
	NS_CATALOGUE_ADDON    = core.NS{Major: "strongbox", Minor: "catalogue", Type: "addon"}    // an addon within a catalogue

	NS_ADDONS_DIR = core.NS{Major: "strongbox", Minor: "addons-dir", Type: "dir"} // a directory containing addons

	NS_SOURCE_UPDATE   = core.NS{Major: "strongbox", Minor: "addon", Type: "update"}
	NS_ADDON           = core.NS{Major: "strongbox", Minor: "addon", Type: ""}                // a merging of different addon data
	NS_INSTALLED_ADDON = core.NS{Major: "strongbox", Minor: "addon", Type: "installed-addon"} // an addon within an addons-dir
	NS_TOC             = core.NS{Major: "strongbox", Minor: "addon", Type: "toc"}             // a .toc file within an installed-addon

	NS_STATS    = core.NS{Major: "strongbox", Minor: "stats", Type: "stats"}         // what strongbox has, counted. in no tab
	NS_SETTINGS = core.NS{Major: "strongbox", Minor: "settings", Type: "preference"} // a mapping of user preferences
)

// extended information about a GameTrack
type GameTrack struct {
	ID    GameTrackID // Retail
	Label string
	// description ?
	// original release date ?
	// classic release date ?
}

// every supported game track and its label, in the order they are offered to the user.
// clj: `specs.clj/game-tracks`
var GAME_TRACK_LIST = []GameTrack{
	{GAMETRACK_RETAIL, "Retail"},
	{GAMETRACK_CLASSIC, "Classic"},
	{GAMETRACK_CLASSIC_TBC, "Classic (TBC)"},
	{GAMETRACK_CLASSIC_WOTLK, "Classic (WotLK)"},
	{GAMETRACK_CLASSIC_CATA, "Classic (Cata)"},
	{GAMETRACK_CLASSIC_MISTS, "Classic (Mists)"},
	{GAMETRACK_FOREVER, "Forever"},
}

// returns the label for `game_track_id`, or the ID itself when it is not supported.
func GameTrackLabel(game_track_id GameTrackID) string {
	for _, gt := range GAME_TRACK_LIST {
		if gt.ID == game_track_id {
			return gt.Label
		}
	}
	return string(game_track_id)
}

type Source = string

const (
	SOURCE_GITHUB Source = "github"
	SOURCE_GITLAB Source = "gitlab"
	SOURCE_WOWI   Source = "wowinterface"

	// dead
	SOURCE_CURSEFORGE          Source = "curseforge"
	SOURCE_TUKUI               Source = "tukui"
	SOURCE_TUKUI_CLASSIC       Source = "tukui-classic"
	SOURCE_TUKUI_CLASSIC_TBC   Source = "tukui-classic-tbc"
	SOURCE_TUKUI_CLASSIC_WOTLK Source = "tukui-classic-wotlk"
)

var SUPPORTED_HOSTS = mapset.NewSet(
	SOURCE_GITHUB,
	SOURCE_GITLAB,
	SOURCE_WOWI,
)

var SUPPORTED_HOSTS_LIST = SUPPORTED_HOSTS.ToSlice()

var DISABLED_HOSTS = mapset.NewSet(
	SOURCE_CURSEFORGE,
	SOURCE_TUKUI,
	SOURCE_TUKUI_CLASSIC,
	SOURCE_TUKUI_CLASSIC_TBC,
	SOURCE_TUKUI_CLASSIC_WOTLK,
)
