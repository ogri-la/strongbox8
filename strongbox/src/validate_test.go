package strongbox

import (
	"net/url"
	"path"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func Test_valid_source_id(t *testing.T) {
	cases := []struct {
		source   Source
		given    string
		expected bool
	}{
		// github
		{SOURCE_GITHUB, "owner/repo", true},
		{SOURCE_GITHUB, "Owner-1/Repo.Name_2-x", true},
		{SOURCE_GITHUB, "a/.github", true},
		{SOURCE_GITHUB, "a/b.", true},
		{SOURCE_GITHUB, strings.Repeat("o", 39) + "/" + strings.Repeat("r", 100), true},
		{SOURCE_GITHUB, strings.Repeat("o", 40) + "/r", false},
		{SOURCE_GITHUB, "o/" + strings.Repeat("r", 101), false},
		{SOURCE_GITHUB, "-owner/repo", false},
		{SOURCE_GITHUB, "owner_x/repo", false},
		{SOURCE_GITHUB, "owner/..", false},
		{SOURCE_GITHUB, "owner/.", false},
		{SOURCE_GITHUB, "../../user", false},
		{SOURCE_GITHUB, "..", false},
		{SOURCE_GITHUB, "owner", false},
		{SOURCE_GITHUB, "owner/", false},
		{SOURCE_GITHUB, "/repo", false},
		{SOURCE_GITHUB, "owner/repo/extra", false},
		{SOURCE_GITHUB, "owner/repo%3Fx=1", false},
		{SOURCE_GITHUB, "owner/repo?x=1", false},
		{SOURCE_GITHUB, "owner/repo#x", false},
		{SOURCE_GITHUB, "owner/re po", false},
		{SOURCE_GITHUB, "owner/rep\x00o", false},
		{SOURCE_GITHUB, "", false},
		// gitlab
		{SOURCE_GITLAB, "woblight/nitro", true},
		{SOURCE_GITLAB, "group/subgroup/project", true},
		{SOURCE_GITLAB, "a/b/c", true},
		{SOURCE_GITLAB, "a/b/c/d", false},
		{SOURCE_GITLAB, "thing-engineering/wowthing/wowthing-sync", true},
		{SOURCE_GITLAB, "a_b/c.d", true},
		{SOURCE_GITLAB, "nitro", false},
		{SOURCE_GITLAB, "a//b", false},
		{SOURCE_GITLAB, "a/b/", false},
		{SOURCE_GITLAB, "a/../b", false},
		{SOURCE_GITLAB, "a/.b", false},
		{SOURCE_GITLAB, "a/-b", false},
		{SOURCE_GITLAB, "a/b%2Fc", false},
		{SOURCE_GITLAB, "a/b?c", false},
		{SOURCE_GITLAB, "a/" + strings.Repeat("b", 256), false},
		// wowinterface
		{SOURCE_WOWI, "1", true},
		{SOURCE_WOWI, "25324", true},
		{SOURCE_WOWI, "9999999999", true},
		{SOURCE_WOWI, "99999999999", false},
		{SOURCE_WOWI, "0", false},
		{SOURCE_WOWI, "0123", false},
		{SOURCE_WOWI, "-1", false},
		{SOURCE_WOWI, "12&x=1", false},
		{SOURCE_WOWI, "12 ", false},
		{SOURCE_WOWI, "", false},
		// other sources
		{SOURCE_CURSEFORGE, "102609", false},
		{Source("example"), "a/b", false},
	}
	for _, c := range cases {
		actual := valid_source_id(c.source, c.given)
		if c.expected {
			assert.NoError(t, actual, "%s %q", c.source, c.given)
		} else {
			assert.Error(t, actual, "%s %q", c.source, c.given)
		}
	}
}

func Test_parse_input_url(t *testing.T) {
	cases := []struct {
		given    string
		expected string // empty when refused
	}{
		{"https://github.com/owner/repo", "https://github.com/owner/repo"},
		{"  https://github.com/owner/repo  ", "https://github.com/owner/repo"},
		{"https://github.com/owner/repo?tab=readme#install", "https://github.com/owner/repo"},
		{"https://github.com/owner/repo?", "https://github.com/owner/repo"},
		{"https://github.com/owner/repo#", "https://github.com/owner/repo"},
		{"http://github.com/owner/repo", "https://github.com/owner/repo"},
		{"HTTP://GitHub.com/owner/repo", "https://github.com/owner/repo"},
		{"http://www.wowinterface.com/downloads/info123", "https://www.wowinterface.com/downloads/info123"},
		{"http://raw.githubusercontent.com/a/b/main/c.json", "https://raw.githubusercontent.com/a/b/main/c.json"},
		{"github.com/owner/repo", "https://github.com/owner/repo"},
		{"github.com/Aviana/HealComm#L1:2", "https://github.com/Aviana/HealComm"},
		{"github.com/owner/repo?tab=a:b", "https://github.com/owner/repo"},
		{"github.com:443/owner/repo", ""},
		{"https://example.org/c.json", "https://example.org/c.json"},
		{"https://github.com", "https://github.com"},
		{"http://example.org/c.json", ""},
		{"ftp://github.com/owner/repo", ""},
		{"file:///etc/passwd", ""},
		{"javascript:alert(1)", ""},
		{"https://user@github.com/owner/repo", ""},
		{"https://user:pass@github.com/owner/repo", ""},
		{"https://github.com:443/owner/repo", ""},
		{"https://github.com:8443/owner/repo", ""},
		{"https://[::1]/x", ""},
		{"https://[::ffff:127.0.0.1]/x", ""},
		{"https://127.0.0.1/x", ""},
		{"https://192.168.1.1/x", ""},
		{"https://github.com/owner/repo%3Fx=1", ""},
		{"https://github.com/owner/repo%2Fx", ""},
		{"https://github.com/owner/repo%23x", ""},
		{"https://github.com/owner/%2E%2E/x", ""},
		{"https://github.com/owner/../x", ""},
		{"https://github.com/owner/./x", ""},
		{"https://github.com/owner/repo%00", ""},
		{"https://github.com/owner/re%0Apo", ""},
		{"/relative/path", ""},
		{"", ""},
		{"https://", ""},
		{"https:opaque", ""},
	}
	for _, c := range cases {
		actual, err := parse_input_url(c.given)
		if c.expected == "" {
			assert.Error(t, err, c.given)
			continue
		}
		if assert.NoError(t, err, c.given) {
			assert.Equal(t, c.expected, actual.String(), c.given)
		}
	}
}

func Test_valid_text(t *testing.T) {
	cases := []struct {
		given        string
		max          int
		allow_breaks bool
		expected     bool
	}{
		{"EveryAddon", 128, false, true},
		{"café ☕", 6, false, true},
		{"café ☕!", 6, false, false},
		{"", 128, false, true},
		{"a\tb", 128, false, false},
		{"a\tb\nc\r\n", 128, true, true},
		{"a\x07b", 128, true, false},
		{"a\x00b", 128, true, false},
		{"a\x7fb", 128, true, false},
		{"a\u0085b", 128, true, false},
		{"caf\xe9", 128, true, false},
	}
	for _, c := range cases {
		actual := valid_text(c.given, c.max, c.allow_breaks)
		if c.expected {
			assert.NoError(t, actual, "%q", c.given)
		} else {
			assert.Error(t, actual, "%q", c.given)
		}
	}
}

// --- fuzz

func FuzzParseInputURL(f *testing.F) {
	for _, seed := range []string{
		"https://github.com/owner/repo?tab=readme#install", "http://github.com/a/b", "https://user@github.com/a",
		"https://github.com:8443/a", "https://github.com/a%3Fb", "github.com/a/b", "https://example.org/x/../y",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, given string) {
		actual, err := parse_input_url(given)
		if err != nil {
			return
		}
		assert.Equal(t, "https", actual.Scheme)
		assert.Empty(t, actual.RawQuery)
		assert.False(t, actual.ForceQuery)
		assert.Empty(t, actual.Fragment)
		assert.Nil(t, actual.User)
		assert.Empty(t, actual.Port())
		assert.NotEmpty(t, actual.Hostname())
		reparsed, err := url.Parse(actual.String())
		assert.NoError(t, err)
		assert.Equal(t, actual.String(), reparsed.String(), "the URL is stable when written and read again")
	})
}

// a source ID that passes its grammar, placed into the URLs strongbox builds, leaves their
// host, path prefix and query unchanged.
func FuzzValidSourceID(f *testing.F) {
	for _, seed := range []string{"owner/repo", "a/b/c", "123", "../x", "a/b%3F", "a/b?x", "a/./b"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, given string) {
		if valid_source_id(SOURCE_GITHUB, given) == nil {
			u, err := url.Parse(github_release_list_url(given))
			assert.NoError(t, err)
			assert.Equal(t, "api.github.com", u.Host)
			assert.Equal(t, "/repos/"+given+"/releases", u.Path)
			assert.Equal(t, path.Clean(u.Path), u.Path)
			assert.Equal(t, "per_page=100&page=1", u.RawQuery)
		}
		if valid_source_id(SOURCE_GITLAB, given) == nil {
			u, err := url.Parse(gitlab_api_url(given) + "/releases")
			assert.NoError(t, err)
			assert.Equal(t, "gitlab.com", u.Host)
			assert.Equal(t, "/api/v4/projects/"+strings.ToLower(given)+"/releases", u.Path)
			assert.Empty(t, u.RawQuery)
			assert.Empty(t, u.Fragment)
		}
		if valid_source_id(SOURCE_WOWI, given) == nil {
			u, err := url.Parse(wowinterface_download_url(given))
			assert.NoError(t, err)
			assert.Equal(t, "cdn.wowinterface.com", u.Host)
			assert.Equal(t, "/downloads/getfile.php", u.Path)
			assert.Equal(t, "id="+given, u.RawQuery)
		}
		for _, source := range []Source{SOURCE_GITHUB, SOURCE_GITLAB, SOURCE_WOWI} {
			if valid_source_id(source, given) == nil {
				assert.True(t, utf8.ValidString(given))
			}
		}
	})
}
