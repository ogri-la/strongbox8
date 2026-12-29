package http_utils

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const test_token = "Bearer s3cr3t-t0k3n"

// returns a policy allowing `hosts`.
func test_policy(hosts ...string) *EgressPolicy {
	policy := NewEgressPolicy()
	policy.AllowHosts(hosts...)
	return policy
}

// returns a client making requests through `policy` to `ft`, with redirects followed by
// the cache layer as in the app. `dir` empty disables caching.
func egress_client(policy *EgressPolicy, ft *FixtureTransport, dir string) *http.Client {
	return &http.Client{
		Transport: &FileCachingRequest{
			Dir:   dir,
			Next:  &Egress{Policy: policy, Next: ft},
			Allow: policy.Check,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func must_parse_url(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	assert.NoError(t, err)
	return u
}

func redirect_to(location string) Fixture {
	return Fixture{Status: http.StatusFound, Header: http.Header{"Location": {location}}}
}

// --- policy

func TestEgressPolicy_Check(t *testing.T) {
	policy := test_policy("api.github.com", "GitLab.com")
	cases := []struct {
		given    string
		expected bool
	}{
		{"https://api.github.com/repos/a/b/releases", true},
		{"https://API.GitHub.com/repos/a/b/releases", true},
		{"https://gitlab.com/api/v4/projects/a%2Fb", true},
		{"https://api.github.com:443/repos/a/b/releases", true},
		{"http://api.github.com/repos/a/b/releases", false},
		{"https://api.github.com:8443/repos/a/b/releases", false},
		{"https://192.168.1.1/admin", false},
		{"https://example.org/file.zip", false},
		{"https://api.github.com.example.org/", false},
		{"https://user:pass@api.github.com/", false},
		{"ftp://api.github.com/", false},
		{"/relative/path", false},
	}
	for _, c := range cases {
		err := policy.Check(must_parse_url(t, c.given))
		if c.expected {
			assert.NoError(t, err, c.given)
		} else {
			assert.ErrorIs(t, err, ErrEgressRefused, c.given)
			if err != nil {
				assert.Contains(t, err.Error(), must_parse_url(t, c.given).Redacted(), "the error names the URL, without a password")
			}
		}
	}
}

func TestEgressPolicy_SetCredential__once_per_host(t *testing.T) {
	policy := test_policy("api.github.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)
	assert.Panics(t, func() { policy.SetCredential("API.github.com", "Authorization", "other") })
}

func TestEgressPolicy__credential_never_printed(t *testing.T) {
	policy := test_policy("api.github.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)
	egress := &Egress{Policy: policy}
	for _, actual := range []string{
		fmt.Sprintf("%v", policy), fmt.Sprintf("%+v", policy), fmt.Sprintf("%#v", policy),
		fmt.Sprintf("%v", egress), fmt.Sprintf("%+v", egress), fmt.Sprintf("%#v", egress),
	} {
		assert.NotContains(t, actual, "s3cr3t")
	}
}

// --- egress transport

func TestEgress__allowed_host(t *testing.T) {
	given := "https://api.github.com/repos/a/b/releases"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("[]")}})
	client := egress_client(test_policy("api.github.com"), ft, "")

	actual, err := Download(client, given, nil, TEST_MAX)
	assert.NoError(t, err)
	assert.Equal(t, "[]", actual.Text)
}

func TestEgress__refused_without_a_request(t *testing.T) {
	for _, given := range []string{
		"https://192.168.1.1/admin",
		"http://api.github.com/repos/a/b/releases",
		"https://api.github.com:8443/repos/a/b/releases",
	} {
		ft := NewFixtureTransport(map[string]Fixture{given: {}})
		// without the cache layer, so the transport itself is shown to refuse
		client := &http.Client{Transport: &Egress{Policy: test_policy("api.github.com"), Next: ft}}

		_, err := Download(client, given, nil, TEST_MAX)
		assert.ErrorIs(t, err, ErrEgressRefused, given)
		assert.Empty(t, ft.Requested(), given)
	}
}

func TestEgress__file_download_refused(t *testing.T) {
	given := "https://example.org/file.zip"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("zip")}})
	output_path := filepath.Join(t.TempDir(), "file.zip")

	err := DownloadFile(egress_client(test_policy("api.github.com"), ft, ""), given, output_path, nil, TEST_MAX, nil)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Empty(t, ft.Requested())
	assert.NoFileExists(t, output_path)
}

func TestEgress__caller_authorization_removed(t *testing.T) {
	given := "https://gitlab.com/api/v4/projects/a%2Fb"
	ft := NewFixtureTransport(map[string]Fixture{given: {}})
	client := egress_client(test_policy("gitlab.com"), ft, "")

	_, err := Download(client, given, map[string]string{"Authorization": "Bearer caller", "Accept": "application/json"}, TEST_MAX)
	assert.NoError(t, err)
	actual := ft.RequestHeaders()[0]
	assert.Empty(t, actual.Get("Authorization"))
	assert.Equal(t, "application/json", actual.Get("Accept"))
}

func TestEgress__credential_only_on_its_host(t *testing.T) {
	api := "https://api.github.com/repos/a/b/releases"
	raw := "https://raw.githubusercontent.com/a/b/main/release.json"
	ft := NewFixtureTransport(map[string]Fixture{api: {}, raw: {}})
	policy := test_policy("api.github.com", "raw.githubusercontent.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)
	client := egress_client(policy, ft, "")

	for _, given := range []string{api, raw} {
		_, err := Download(client, given, nil, TEST_MAX)
		assert.NoError(t, err)
	}
	actual := ft.RequestHeaders()
	assert.Equal(t, test_token, actual[0].Get("Authorization"))
	assert.Empty(t, actual[1].Get("Authorization"))
}

func TestEgress__request_not_modified(t *testing.T) {
	given := "https://api.github.com/repos/a/b/releases"
	ft := NewFixtureTransport(map[string]Fixture{given: {}})
	policy := test_policy("api.github.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)
	req, _ := http.NewRequest(http.MethodGet, given, nil)
	req.Header.Set("Authorization", "Bearer caller")

	resp, err := (&Egress{Policy: policy, Next: ft}).RoundTrip(req)
	assert.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, "Bearer caller", req.Header.Get("Authorization"), "a RoundTripper does not change its input")
}

// --- redirects

func TestRedirect__disallowed_target(t *testing.T) {
	given := "https://gitlab.com/a/b/-/releases/v1/downloads/x.zip"
	ft := NewFixtureTransport(map[string]Fixture{
		given:                          redirect_to("https://example.org/file.zip"),
		"https://example.org/file.zip": {Body: []byte("zip")},
	})
	_, err := Download(egress_client(test_policy("gitlab.com"), ft, ""), given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Equal(t, []string{given}, ft.Requested(), "example.org is not contacted")
}

func TestRedirect__plain_http_target(t *testing.T) {
	given := "https://gitlab.com/a/b/-/releases/v1/downloads/x.zip"
	ft := NewFixtureTransport(map[string]Fixture{
		given:                         redirect_to("http://gitlab.com/a/b/x.zip"),
		"http://gitlab.com/a/b/x.zip": {Body: []byte("zip")},
	})
	_, err := Download(egress_client(test_policy("gitlab.com"), ft, ""), given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Equal(t, []string{given}, ft.Requested())
}

// returns fixtures for a chain of `n` redirects on gitlab.com, ending in a 200.
func redirect_chain(n int) (string, map[string]Fixture) {
	routes := map[string]Fixture{}
	hop := func(i int) string { return fmt.Sprintf("https://gitlab.com/hop/%d", i) }
	for i := range n {
		routes[hop(i)] = redirect_to(hop(i + 1))
	}
	routes[hop(n)] = Fixture{Body: []byte("end")}
	return hop(0), routes
}

func TestRedirect__at_most_ten(t *testing.T) {
	given, routes := redirect_chain(10)
	ft := NewFixtureTransport(routes)
	actual, err := Download(egress_client(test_policy("gitlab.com"), ft, ""), given, nil, TEST_MAX)
	assert.NoError(t, err)
	assert.Equal(t, "end", actual.Text)

	given, routes = redirect_chain(11)
	ft = NewFixtureTransport(routes)
	_, err = Download(egress_client(test_policy("gitlab.com"), ft, ""), given, nil, TEST_MAX)
	assert.ErrorContains(t, err, "too many redirects")
	assert.Len(t, ft.Requested(), 11)
}

func TestRedirect__status_codes_and_relative_location(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		given := "https://gitlab.com/a/b/x.zip"
		ft := NewFixtureTransport(map[string]Fixture{
			given:                          {Status: status, Header: http.Header{"Location": {"/a/b/y.zip"}}},
			"https://gitlab.com/a/b/y.zip": {Body: []byte("zip")},
		})
		actual, err := Download(egress_client(test_policy("gitlab.com"), ft, ""), given, nil, TEST_MAX)
		assert.NoError(t, err, status)
		assert.Equal(t, "zip", actual.Text, status)
	}
}

func TestRedirect__without_location(t *testing.T) {
	given := "https://gitlab.com/a/b/x.zip"
	ft := NewFixtureTransport(map[string]Fixture{given: {Status: http.StatusFound}})
	_, err := Download(egress_client(test_policy("gitlab.com"), ft, ""), given, nil, TEST_MAX)
	assert.ErrorContains(t, err, "location")
}

func TestRedirect__only_accept_and_user_agent_carried(t *testing.T) {
	given := "https://github.com/a/b/releases/download/v1/x.zip"
	target := "https://release-assets.githubusercontent.com/x"
	ft := NewFixtureTransport(map[string]Fixture{given: redirect_to(target), target: {Body: []byte("zip")}})
	client := egress_client(test_policy("github.com", "release-assets.githubusercontent.com"), ft, "")

	_, err := Download(client, given, map[string]string{"X-Custom": "1", "Accept": "application/octet-stream"}, TEST_MAX)
	assert.NoError(t, err)
	actual := ft.RequestHeaders()[1]
	assert.Empty(t, actual.Get("X-Custom"))
	assert.Equal(t, "application/octet-stream", actual.Get("Accept"))
	assert.Equal(t, UserAgent(), actual.Get("User-Agent"))
}

func TestRedirect__credential_per_hop(t *testing.T) {
	api := "https://api.github.com/repos/a/b/releases/assets/1"
	other := "https://release-assets.githubusercontent.com/x"
	back := "https://api.github.com/final"
	ft := NewFixtureTransport(map[string]Fixture{api: redirect_to(other), other: redirect_to(back), back: {}})
	policy := test_policy("api.github.com", "release-assets.githubusercontent.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)

	_, err := Download(egress_client(policy, ft, ""), api, nil, TEST_MAX)
	assert.NoError(t, err)
	actual := ft.RequestHeaders()
	assert.Len(t, actual, 3)
	assert.Equal(t, test_token, actual[0].Get("Authorization"))
	assert.Empty(t, actual[1].Get("Authorization"), "not carried to another host")
	assert.Equal(t, test_token, actual[2].Get("Authorization"), "added again on its own host")
}

func TestRedirect__cached_under_original_key(t *testing.T) {
	given := "https://gitlab.com/a/b/-/releases/v1/downloads/release.json"
	target := "https://cdn.artifacts.gitlab-static.net/x/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: redirect_to(target), target: {Body: []byte("{}")}})
	client := egress_client(test_policy("gitlab.com", "cdn.artifacts.gitlab-static.net"), ft, t.TempDir())

	for range 2 {
		actual, err := Download(client, given, nil, TEST_MAX)
		assert.NoError(t, err)
		assert.Equal(t, "{}", actual.Text)
	}
	assert.Equal(t, []string{given, target}, ft.Requested(), "the second request is served from the cache")
}

func TestFileCachingRequest__cached_entry_for_host_no_longer_allowed(t *testing.T) {
	given := "https://gitlab.com/a/b/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("{}")}})
	dir := t.TempDir()
	_, err := Download(egress_client(test_policy("gitlab.com"), ft, dir), given, nil, TEST_MAX)
	assert.NoError(t, err)

	_, err = Download(egress_client(test_policy("github.com"), ft, dir), given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Len(t, ft.Requested(), 1)
}

// --- cache modes

func file_mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	stat, err := os.Stat(path)
	assert.NoError(t, err)
	return stat.Mode().Perm()
}

func TestFileCachingRequest__private_modes(t *testing.T) {
	given := "https://gitlab.com/a/b/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("{}")}})
	dir := filepath.Join(t.TempDir(), "cache")
	now := time.Now()
	x := &FileCachingRequest{Dir: dir, Next: ft, Now: func() time.Time { return now }, Allow: allow_any}
	client := &http.Client{Transport: x}

	_, err := Download(client, given, nil, TEST_MAX)
	assert.NoError(t, err)
	req, _ := http.NewRequest(http.MethodGet, given, nil)
	entry := cache_path(dir, make_cache_key(req))
	assert.Equal(t, os.FileMode(0o700), file_mode(t, dir))
	assert.Equal(t, os.FileMode(0o600), file_mode(t, entry))

	// an expired entry written by an earlier version, readable by everyone, is replaced
	// with a private one
	assert.NoError(t, os.Chmod(entry, 0o644))
	now = now.Add(2 * DEFAULT_CACHE_MAX_AGE)
	_, err = Download(client, given, nil, TEST_MAX)
	assert.NoError(t, err)
	assert.Len(t, ft.Requested(), 2)
	assert.Equal(t, os.FileMode(0o600), file_mode(t, entry))
}

func TestSecureCacheDir(t *testing.T) {
	given := filepath.Join(t.TempDir(), "cache")
	assert.NoError(t, SecureCacheDir(given), "a missing cache directory is not an error")

	assert.NoError(t, os.Mkdir(given, 0o755))
	assert.NoError(t, os.Chmod(given, 0o755))
	assert.NoError(t, SecureCacheDir(given))
	assert.Equal(t, os.FileMode(0o700), file_mode(t, given))
}

// --- logging

func TestEgress__credential_not_logged(t *testing.T) {
	api := "https://api.github.com/repos/a/b/releases"
	other := "https://release-assets.githubusercontent.com/x"
	ft := NewFixtureTransport(map[string]Fixture{
		api:   redirect_to(other),
		other: {Status: http.StatusForbidden},
	})
	policy := test_policy("api.github.com", "release-assets.githubusercontent.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(prev)

	client := egress_client(policy, ft, t.TempDir())
	_, err := Download(client, api, nil, TEST_MAX)
	assert.NoError(t, err)
	_, err = Download(client, "https://example.org/x", nil, TEST_MAX)
	assert.Error(t, err)
	slog.Debug("policy", "policy", policy, "egress", &Egress{Policy: policy})

	actual := buf.String()
	assert.NotEmpty(t, actual)
	assert.False(t, strings.Contains(actual, "s3cr3t"), actual)
	assert.True(t, errors.Is(err, ErrEgressRefused))
}

// a cached response holds no credential.
func TestEgress__credential_not_cached(t *testing.T) {
	api := "https://api.github.com/repos/a/b/releases"
	ft := NewFixtureTransport(map[string]Fixture{api: {Body: []byte("[]")}})
	policy := test_policy("api.github.com")
	policy.SetCredential("api.github.com", "Authorization", test_token)
	dir := t.TempDir()

	_, err := Download(egress_client(policy, ft, dir), api, nil, TEST_MAX)
	assert.NoError(t, err)
	assert.Equal(t, test_token, ft.RequestHeaders()[0].Get("Authorization"))
	entries, _ := os.ReadDir(dir)
	assert.NotEmpty(t, entries, "the response is cached")
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		assert.NoError(t, err)
		assert.NotContains(t, string(b), "s3cr3t")
	}
}

// --- failing closed

func TestFileCachingRequest__no_allow_refuses(t *testing.T) {
	given := "https://gitlab.com/a/b/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("{}")}})
	client := &http.Client{Transport: &FileCachingRequest{Next: ft}}

	_, err := Download(client, given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Empty(t, ft.Requested())
}

func TestFileCachingRequest__no_next_refuses(t *testing.T) {
	client := &http.Client{Transport: &FileCachingRequest{Allow: allow_any}}

	_, err := Download(client, "https://gitlab.com/a/b/release.json", nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
}

func TestEgress__no_policy_refuses(t *testing.T) {
	given := "https://gitlab.com/a/b/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("{}")}})
	client := &http.Client{Transport: &Egress{Next: ft}}

	_, err := Download(client, given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Empty(t, ft.Requested())
}

// --- cached redirects

// a cached response is not served when a host its redirect passed through is no longer
// allowed. the request is made again, and the policy refuses the redirect.
func TestRedirect__cached_entry_for_redirect_host_no_longer_allowed(t *testing.T) {
	given := "https://gitlab.com/a/b/-/releases/v1/downloads/release.json"
	target := "https://cdn.artifacts.gitlab-static.net/x/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: redirect_to(target), target: {Body: []byte("{}")}})
	dir := t.TempDir()
	_, err := Download(egress_client(test_policy("gitlab.com", "cdn.artifacts.gitlab-static.net"), ft, dir), given, nil, TEST_MAX)
	assert.NoError(t, err)

	_, err = Download(egress_client(test_policy("gitlab.com"), ft, dir), given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
	assert.Equal(t, []string{given, target, given}, ft.Requested())
}

// a cache entry records the hosts a redirect passed through, not their paths or queries,
// which may hold signed tokens.
func TestRedirect__cached_entry_holds_hosts_only(t *testing.T) {
	given := "https://gitlab.com/a/b/-/releases/v1/downloads/release.json"
	target := "https://cdn.artifacts.gitlab-static.net/x/release.json?token=s3cr3t"
	ft := NewFixtureTransport(map[string]Fixture{given: redirect_to(target), target: {Body: []byte("{}")}})
	dir := t.TempDir()
	_, err := Download(egress_client(test_policy("gitlab.com", "cdn.artifacts.gitlab-static.net"), ft, dir), given, nil, TEST_MAX)
	assert.NoError(t, err)

	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 1)
	actual, _ := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	assert.Contains(t, string(actual), "https://cdn.artifacts.gitlab-static.net")
	assert.NotContains(t, string(actual), "s3cr3t")
}

// a response header with the name the cache records redirects under is replaced, so a
// host cannot add or remove entries.
func TestRedirect__cache_via_header_from_host_replaced(t *testing.T) {
	given := "https://gitlab.com/a/b/release.json"
	ft := NewFixtureTransport(map[string]Fixture{given: {Body: []byte("{}"), Header: http.Header{cache_via_header: {"https://example.org"}}}})
	dir := t.TempDir()
	client := egress_client(test_policy("gitlab.com"), ft, dir)

	for range 2 {
		actual, err := Download(client, given, nil, TEST_MAX)
		assert.NoError(t, err)
		assert.Empty(t, actual.Header.Values(cache_via_header))
	}
	assert.Len(t, ft.Requested(), 1, "the second request is served from the cache")
}
