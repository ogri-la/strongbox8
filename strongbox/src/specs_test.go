package strongbox

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// returns the game track issues raised for an nfo holding `game_track_id`.
// the fixture is otherwise valid under the full nfo schema, so any issue is the game
// track's.
func nfo_game_track_issues(game_track_id GameTrackID) int {
	nfo := test_fixture_nfo_single
	nfo.Source = SOURCE_GITHUB // the fixture's curseforge is no longer a supported host
	nfo.SourceMapList = []SourceMap{{Source: SOURCE_GITHUB, SourceID: nfo.SourceID}}
	nfo.InstalledGameTrackID = game_track_id
	count := 0
	for _, issue := range _nfo_schema.Validate(&nfo) {
		if issue.PathString() == "InstalledGameTrackID" {
			count++
		}
	}
	return count
}

func TestNFOSchema__game_track(t *testing.T) {
	for _, game_track_id := range SUPPORTED_GAME_TRACKS.ToSlice() {
		assert.Equal(t, 0, nfo_game_track_issues(game_track_id), game_track_id)
	}
}

func TestNFOSchema__game_track__rejected(t *testing.T) {
	var cases = []GameTrackID{"nonsense", "mainline", "wrath", ""}
	for _, game_track_id := range cases {
		assert.NotEqual(t, 0, nfo_game_track_issues(game_track_id), game_track_id)
	}
}

// strongbox writes only live game tracks. an nfo written by strongbox 7.x under a
// compound game track is read as its first game track.
func TestNFOSchema__game_track__compound_rejected(t *testing.T) {
	assert.NotEqual(t, 0, nfo_game_track_issues(GAMETRACK_RETAIL_CLASSIC))
	assert.NotEqual(t, 0, nfo_game_track_issues(GAMETRACK_CLASSIC_RETAIL))
	for given, expected := range map[GameTrackID]GameTrackID{GAMETRACK_RETAIL_CLASSIC: GAMETRACK_RETAIL, GAMETRACK_CLASSIC_RETAIL: GAMETRACK_CLASSIC} {
		actual, err := parse_nfo_file([]byte(`{"installed-version": "1", "name": "a", "group-id": "x", "primary?": true,
			"source": "github", "source-id": "a/b", "installed-game-track": "` + given + `"}`))
		assert.NoError(t, err)
		top, _ := actual.Top()
		assert.Equal(t, expected, top.InstalledGameTrackID)
	}
}

func Test_format_zog_issues(t *testing.T) {
	hosts := fmt.Sprint(SUPPORTED_HOSTS_LIST) // from a set, in a different order each run
	cases := []struct {
		name     string
		given    func(*NFO)
		expected string
	}{
		{"valid", func(*NFO) {}, ""},
		{"missing", func(n *NFO) { n.Name = "" }, "Name: is required ()"},
		{"many, sorted", func(n *NFO) { n.Source = "nowhere"; n.Name = "" },
			"Name: is required (); Source: string must be one of " + hosts + " (nowhere)"},
		{"nested", func(n *NFO) { n.SourceMapList = append(n.SourceMapList, SourceMap{Source: "nowhere"}) },
			"SourceMapList[1].Source: string must be one of " + hosts + " (nowhere); SourceMapList[1].SourceID: is required ()"},
	}
	for _, c := range cases {
		nfo := test_fixture_nfo_single
		nfo.Source, nfo.SourceID = SOURCE_GITHUB, "a/b"
		nfo.SourceMapList = []SourceMap{{Source: SOURCE_GITHUB, SourceID: "a/b"}}
		c.given(&nfo)
		assert.Equal(t, c.expected, format_zog_issues(_nfo_schema.Validate(&nfo)), c.name)
	}
}

func Test_format_zog_issues__whole_value(t *testing.T) {
	nfo := test_fixture_nfo_single
	nfo.InstalledGameTrackID = "nonsense"
	assert.Equal(t, "$root: unknown installed game track: nonsense (<nil>)", format_zog_issues(nfo.Valid()))
}
