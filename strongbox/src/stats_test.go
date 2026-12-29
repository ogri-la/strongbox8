package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func Test_count_addons(t *testing.T) {
	here, elsewhere := MakeAddonsDir("/here"), MakeAddonsDir("/elsewhere")
	ca := func(source Source, starred bool) CatalogueAddon {
		return CatalogueAddon{Source: source, starred: starred}
	}
	given := []core.Result{
		{Item: here}, {Item: elsewhere}, {Item: Settings{}},
		{Item: ca("github", true)}, {Item: ca("github", false)}, {Item: ca("wowinterface", false)},
		{Item: Addon{AddonsDir: &here, Source: "github", CatalogueAddon: &CatalogueAddon{}, Size: 1 << 20}},
		{Item: Addon{AddonsDir: &here, IsIgnored: true, Size: 1 << 20}},
		{Item: Addon{AddonsDir: &elsewhere, Source: "github", Size: 1 << 20}},
	}
	actual := count_addons(given, "/here")
	expected := Stats{
		Catalogue:  catalogue_stats{Addons: 3, Starred: 1, ByHost: map[string]int{"github": 2, "wowinterface": 1}},
		Installed:  installed_stats{Addons: 2, Matched: 1, Ignored: 1, Size: "2 MiB", ByHost: map[string]int{"github": 1, "none": 1}, bytes: 2 << 20},
		AddonsDirs: 2,
	}
	assert.Equal(t, expected, actual)
	assert.Equal(t, "3 addons in catalogue, 2 installed addons, 1 matched, 2 addon dirs", status_line(actual))
}

func Test_status_line(t *testing.T) {
	assert.Equal(t, "", status_line(Stats{}))
	assert.Equal(t, "1 addon dir", status_line(Stats{AddonsDirs: 1}))
	given := Stats{Catalogue: catalogue_stats{Addons: 6139}, Installed: installed_stats{Addons: 23, Matched: 5}, AddonsDirs: 2}
	assert.Equal(t, "6,139 addons in catalogue, 23 installed addons, 5 matched, 2 addon dirs", status_line(given))
}

func Test_parse_github_stats(t *testing.T) {
	resets := time.Now().Add(12*time.Minute + 30*time.Second).Unix()
	actual, err := parse_github_stats(fmt.Appendf(nil, `{"resources": {"core": {"limit": 60, "remaining": 41, "reset": %d}}}`, resets))
	assert.NoError(t, err)
	assert.Equal(t, github_stats{Limit: 60, Remaining: 41, Resets: "12 minutes from now"}, actual)
	for _, given := range []string{``, `[]`, `{}`, `{"resources": {}}`, `{"resources": {"core": {"limit": "60"}}}`} {
		_, err := parse_github_stats([]byte(given))
		assert.Error(t, err, given)
	}
}

// the statistics are put in state as they are now, with GitHub's limit when it answers.
func Test_ShowStats(t *testing.T) {
	const token = "secret-token"
	app, _, ft := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}})
	RegisterGithubToken(app, func(string) string { return token })
	shown := func() string {
		ShowStats(app)
		b, err := json.Marshal(app.GetResult(ID_STATS).Item)
		assert.NoError(t, err)
		return string(b)
	}
	assert.Contains(t, shown(), `"addons":1`)
	assert.NotContains(t, shown(), "GitHub")

	ft.Set(GITHUB_RATE_LIMIT_URL, http_utils.Fixture{Body: fmt.Appendf(nil, `{"resources": {"core": {"limit": 5000, "remaining": 4000, "reset": %d}}}`, time.Now().Unix()+90)})
	actual := shown()
	assert.Contains(t, actual, `"requests left":4000`)
	assert.Contains(t, actual, `"using a token":true`)
	assert.NotContains(t, actual, token)
}

// counting the full catalogue, done after changes to state:
//
//	go test -run ^$ -bench current_stats ./src
func Benchmark_current_stats(b *testing.B) {
	result_list := []core.Result{}
	for i := range 12278 {
		result_list = append(result_list, core.Result{Item: CatalogueAddon{Source: []Source{"github", "wowinterface"}[i%2]}})
	}
	for b.Loop() {
		status_line(count_addons(result_list, "/here"))
	}
}
