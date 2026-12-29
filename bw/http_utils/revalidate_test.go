package http_utils

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const (
	test_thing     = "https://example.org/thing"
	test_thing_cdn = "https://cdn.example.org/thing"
)

// answers each request for a URL with the next of its responses, repeating the last.
type script_transport struct {
	script  map[string][]any // URL => `Fixture` or `error`
	request []*http.Request
}

func (st *script_transport) RoundTrip(req *http.Request) (*http.Response, error) {
	st.request = append(st.request, req)
	raw_url := req.URL.String()
	step_list := st.script[raw_url]
	step := step_list[0]
	if len(step_list) > 1 {
		st.script[raw_url] = step_list[1:]
	}
	if err, is_err := step.(error); is_err {
		return nil, err
	}
	return NewFixtureTransport(map[string]Fixture{raw_url: step.(Fixture)}).RoundTrip(req)
}

// returns the `If-None-Match` header of each request made.
func (st *script_transport) etags_sent() []string {
	out := []string{}
	for _, req := range st.request {
		out = append(out, req.Header.Get("If-None-Match"))
	}
	return out
}

func with_etag(body string, etag string) Fixture {
	return Fixture{Body: []byte(body), Header: http.Header{"Etag": {etag}}}
}

// a caching client over scripted responses, with a clock the test moves.
type cache_fixture struct {
	x      *FileCachingRequest
	st     *script_transport
	client *http.Client
	now    time.Time
}

func new_cache_fixture(t *testing.T, script map[string][]any) *cache_fixture {
	t.Helper()
	cf := &cache_fixture{st: &script_transport{script: script}, now: time.Now()}
	cf.x = &FileCachingRequest{Dir: filepath.Join(t.TempDir(), "cache"), Now: func() time.Time { return cf.now }, Next: cf.st, Allow: allow_any}
	cf.client = &http.Client{Transport: cf.x}
	return cf
}

func (cf *cache_fixture) get(t *testing.T) *ResponseWrapper {
	t.Helper()
	resp, err := Download(cf.client, test_thing, nil, TEST_MAX)
	assert.NoError(t, err)
	return resp
}

func capture_messages(t *testing.T, fn func()) string {
	t.Helper()
	buf := bytes.Buffer{}
	prev := slog.Default()
	defer slog.SetDefault(prev)
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	fn()
	return buf.String()
}

// --- revalidating responses

func TestRevalidate__unchanged(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `W/"1"`), Fixture{Status: 304}}})
	cf.get(t)
	cf.now = cf.now.Add(2 * time.Hour)

	actual := cf.get(t)
	assert.Equal(t, 200, actual.StatusCode)
	assert.Equal(t, "hello", actual.Text)
	assert.Equal(t, []string{"", `W/"1"`}, cf.st.etags_sent())

	cf.now = cf.now.Add(30 * time.Minute)
	assert.Equal(t, "hello", cf.get(t).Text)
	assert.Len(t, cf.st.request, 2, "as fresh as a new entry")
}

func TestRevalidate__changed(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`), with_etag("changed", `"2"`), Fixture{Status: 304}}})
	cf.get(t)
	cf.now = cf.now.Add(2 * time.Hour)
	assert.Equal(t, "changed", cf.get(t).Text)
	cf.now = cf.now.Add(2 * time.Hour)
	assert.Equal(t, "changed", cf.get(t).Text)
	assert.Equal(t, []string{"", `"1"`, `"2"`}, cf.st.etags_sent())
}

func TestRevalidate__no_etag(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {Fixture{Body: []byte("hello")}}})
	cf.get(t)
	cf.now = cf.now.Add(2 * time.Hour)
	cf.get(t)
	assert.Equal(t, []string{"", ""}, cf.st.etags_sent())
}

// only the host that sent the `ETag` receives it.
func TestRevalidate__behind_a_redirect(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{
		test_thing:     {redirect_to(test_thing_cdn)},
		test_thing_cdn: {with_etag("hello", `"1"`), Fixture{Status: 304}},
	})
	cf.get(t)
	cf.now = cf.now.Add(2 * time.Hour)
	assert.Equal(t, "hello", cf.get(t).Text)
	assert.Equal(t, []string{"", "", "", `"1"`}, cf.st.etags_sent())
	cf.get(t)
	assert.Len(t, cf.st.request, 4)
}

func TestFileCachingRequest_Expire(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`), Fixture{Status: 304}}})
	cf.get(t)
	cf.now = cf.now.Add(10 * time.Minute)
	cf.x.Expire()
	cf.now = cf.now.Add(time.Second)
	for range 2 {
		assert.Equal(t, "hello", cf.get(t).Text)
	}
	assert.Equal(t, []string{"", `"1"`}, cf.st.etags_sent(), "asked once, then fresh")
}

// --- request limits

func TestRequestLimit__stored_response_used(t *testing.T) {
	for label, given := range map[string]Fixture{
		"429":               {Status: 429},
		"403, none left":    {Status: 403, Header: http.Header{"X-Ratelimit-Remaining": {"0"}}},
		"403, retry later":  {Status: 403, Header: http.Header{"Retry-After": {"60"}}},
		"429, has an etag ": {Status: 429, Header: http.Header{"Etag": {`"2"`}}},
	} {
		t.Run(label, func(t *testing.T) {
			cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`), given}})
			cf.get(t)
			cf.now = cf.now.Add(26 * time.Hour)
			actual := capture_messages(t, func() {
				resp := cf.get(t)
				assert.Equal(t, 200, resp.StatusCode)
				assert.Equal(t, "hello", resp.Text)
			})
			assert.Contains(t, actual, test_thing)
			assert.Contains(t, actual, "26h0m0s")
			cf.get(t)
			assert.Len(t, cf.st.request, 3, "still expired")
		})
	}
}

func TestRequestLimit__not_used(t *testing.T) {
	for _, given := range []Fixture{
		{Status: 403},
		{Status: 403, Header: http.Header{"X-Ratelimit-Remaining": {"12"}}},
		{Status: 404},
		{Status: 500},
	} {
		cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`), given}})
		cf.get(t)
		cf.now = cf.now.Add(2 * time.Hour)
		assert.Equal(t, given.Status, cf.get(t).StatusCode)
	}
}

func TestRequestLimit__nothing_stored(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {Fixture{Status: 429}}})
	assert.Equal(t, 429, cf.get(t).StatusCode)
}

// --- revalidating files

func (cf *cache_fixture) download_file(t *testing.T, path string) string {
	t.Helper()
	assert.NoError(t, DownloadFile(cf.client, test_thing, path, nil, TEST_MAX, nil))
	b, err := os.ReadFile(path)
	assert.NoError(t, err)
	return string(b)
}

func TestDownloadFile__unchanged(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{
		test_thing:     {redirect_to(test_thing_cdn)},
		test_thing_cdn: {with_etag("hello", `"1"`), Fixture{Status: 304}},
	})
	path := filepath.Join(t.TempDir(), "thing")
	cf.download_file(t, path)
	old := time.Now().Add(-2 * time.Hour)
	assert.NoError(t, os.Chtimes(path, old, old))

	assert.Equal(t, "hello", cf.download_file(t, path))
	assert.Equal(t, []string{"", "", "", `"1"`}, cf.st.etags_sent())
	stat, _ := os.Stat(path)
	assert.WithinDuration(t, time.Now(), stat.ModTime(), time.Minute)
}

func TestDownloadFile__changed(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`), with_etag("changed", `"2"`), Fixture{Status: 304}}})
	path := filepath.Join(t.TempDir(), "thing")
	cf.download_file(t, path)
	assert.Equal(t, "changed", cf.download_file(t, path))
	assert.Equal(t, "changed", cf.download_file(t, path))
	assert.Equal(t, []string{"", `"1"`, `"2"`}, cf.st.etags_sent())
}

func TestDownloadFile__missing_or_altered(t *testing.T) {
	for label, alter := range map[string]func(path string) error{
		"missing": os.Remove,
		"altered": func(path string) error { return os.WriteFile(path, []byte("jello"), 0o644) },
	} {
		t.Run(label, func(t *testing.T) {
			cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`)}})
			path := filepath.Join(t.TempDir(), "thing")
			cf.download_file(t, path)
			assert.NoError(t, alter(path))
			assert.Equal(t, "hello", cf.download_file(t, path))
			assert.Equal(t, []string{"", ""}, cf.st.etags_sent())
		})
	}
}

// a file kept as it is counts as all of it at once.
func TestDownloadFile__unchanged_progress(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`), Fixture{Status: 304}}})
	path := filepath.Join(t.TempDir(), "thing")
	cf.download_file(t, path)
	actual := [][2]int64{}
	err := DownloadFile(cf.client, test_thing, path, nil, TEST_MAX, func(done, total int64) { actual = append(actual, [2]int64{done, total}) })
	assert.NoError(t, err)
	assert.Equal(t, [][2]int64{{5, 5}}, actual)
}

// a host that says a file is unchanged when it was not asked is an error.
func TestDownloadFile__unasked_304(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {Fixture{Status: 304}}})
	path := filepath.Join(t.TempDir(), "thing")
	assert.Error(t, DownloadFile(cf.client, test_thing, path, nil, TEST_MAX, nil))
	assert.NoFileExists(t, path)
}

// --- clearing

func TestClearCache(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("hello", `"1"`)}})
	path := filepath.Join(filepath.Dir(cf.x.Dir), "thing")
	cf.get(t)
	cf.download_file(t, path)

	actual, err := ClearCache(cf.x.Dir)
	assert.NoError(t, err)
	assert.Equal(t, 2, actual, "the response and the record of the file")
	entries, _ := os.ReadDir(cf.x.Dir)
	assert.Empty(t, entries)
	stat, err := os.Stat(cf.x.Dir)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), stat.Mode().Perm())
	assert.FileExists(t, path)

	cf.get(t)
	cf.download_file(t, path)
	assert.Equal(t, []string{"", "", "", ""}, cf.st.etags_sent())
}

func TestClearCache__missing_dir(t *testing.T) {
	actual, err := ClearCache(filepath.Join(t.TempDir(), "nope"))
	assert.NoError(t, err)
	assert.Zero(t, actual)
}

// --- repeating

// a client over scripted responses that records the waits between attempts.
func retry_client(script ...any) (*http.Client, *script_transport, *[]time.Duration) {
	st := &script_transport{script: map[string][]any{test_thing: script}}
	wait_list := &[]time.Duration{}
	return &http.Client{Transport: &Retry{Next: st, Wait: func(_ context.Context, d time.Duration) error {
		*wait_list = append(*wait_list, d)
		return nil
	}}}, st, wait_list
}

func TestRetry(t *testing.T) {
	ok := Fixture{Body: []byte("hello")}
	reset := &net.OpError{Op: "read", Err: os.NewSyscallError("read", syscall.ECONNRESET)}
	lookup := &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "example.org", IsNotFound: true}}
	for _, given := range []struct {
		label    string
		script   []any
		expected int // status, zero for an error
		attempts int
	}{
		{"second attempt succeeds", []any{Fixture{Status: 503}, ok}, 200, 2},
		{"every attempt fails", []any{Fixture{Status: 500}}, 500, 3},
		{"bad gateway", []any{Fixture{Status: 502}, Fixture{Status: 504}, ok}, 200, 3},
		{"connection reset", []any{reset, ok}, 200, 2},
		{"connection closed", []any{io.EOF, ok}, 200, 2},
		{"timed out", []any{&net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}, ok}, 200, 2},
		{"connection reset every time", []any{reset}, 0, 3},
		{"not found", []any{Fixture{Status: 404}}, 404, 1},
		{"not implemented", []any{Fixture{Status: 501}}, 501, 1},
		{"limited", []any{Fixture{Status: 429}}, 429, 1},
		{"name not found", []any{lookup}, 0, 1},
		{"network unreachable", []any{&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ENETUNREACH)}}, 0, 1},
		{"no route to host", []any{&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.EHOSTUNREACH)}}, 0, 1},
		{"refused", []any{ErrEgressRefused}, 0, 1},
		{"too large", []any{ErrTooLarge}, 0, 1},
		{"unknown error", []any{errors.New("no fixture")}, 0, 1},
	} {
		t.Run(given.label, func(t *testing.T) {
			client, st, wait_list := retry_client(given.script...)
			log := capture_messages(t, func() {
				resp, err := Download(client, test_thing, nil, TEST_MAX)
				if given.expected == 0 {
					assert.Error(t, err)
				} else if assert.NoError(t, err) {
					assert.Equal(t, given.expected, resp.StatusCode)
				}
			})
			assert.Len(t, st.request, given.attempts)
			expected := []time.Duration{time.Second, 2 * time.Second}[:given.attempts-1]
			assert.Equal(t, expected, append([]time.Duration{}, *wait_list...))
			assert.Equal(t, given.attempts > 1, log != "", log)
		})
	}
}

func TestRetry__cancelled_while_waiting(t *testing.T) {
	st := &script_transport{script: map[string][]any{test_thing: {Fixture{Status: 500}}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	u, _ := url.Parse(test_thing)
	_, err := (&Retry{Next: st}).RoundTrip((&http.Request{Method: "GET", URL: u}).WithContext(ctx))
	assert.ErrorIs(t, err, context.Canceled)
	assert.Len(t, st.request, 1)
}

func TestRetry__no_next_refuses(t *testing.T) {
	_, err := Download(&http.Client{Transport: &Retry{}}, test_thing, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrEgressRefused)
}

// a request asking for its answer not to be stored is answered by the host each time.
func TestFileCachingRequest__no_store(t *testing.T) {
	cf := new_cache_fixture(t, map[string][]any{test_thing: {with_etag("one", `"1"`), with_etag("two", `"2"`)}})
	get := func() string {
		resp, err := Download(cf.client, test_thing, map[string]string{"Cache-Control": "no-store"}, TEST_MAX)
		assert.NoError(t, err)
		return resp.Text
	}
	assert.Equal(t, "one", get())
	assert.Equal(t, "two", get())
	assert.Equal(t, []string{"", ""}, cf.st.etags_sent())
}
