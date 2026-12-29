package http_utils

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

const TEST_MAX int64 = 1 << 20 // 1 MiB

// a body that never ends, counting the bytes read from it.
type endless_body struct {
	read *atomic.Int64
}

func (b endless_body) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	b.read.Add(int64(len(p)))
	return len(p), nil
}

// returns a fixture whose body never ends, declaring `content_length`, and the count of
// bytes read from it.
func endless_fixture(content_length int64) (Fixture, *atomic.Int64) {
	read := &atomic.Int64{}
	return Fixture{
		Stream:        func() io.Reader { return endless_body{read: read} },
		ContentLength: content_length,
	}, read
}

// returns a server answering every request with `n` bytes, sent without a
// `Content-Length` so the size is known only from the bytes received.
func chunked_server(t *testing.T, n int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		io.Copy(w, io.LimitReader(endless_body{read: &atomic.Int64{}}, n))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func dir_entries(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestDownload__body_over_maximum(t *testing.T) {
	srv := chunked_server(t, 2*TEST_MAX)
	cache_dir := t.TempDir()
	client := &http.Client{Transport: &FileCachingRequest{Dir: cache_dir, Next: DefaultTransport(), Allow: allow_any}}

	_, err := Download(client, srv.URL+"/thing", nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrTooLarge)
	assert.ErrorContains(t, err, "1 MiB")
	assert.ErrorContains(t, err, srv.URL+"/thing")
	assert.Empty(t, dir_entries(t, cache_dir))
}

func TestDownload__content_length_over_maximum(t *testing.T) {
	given := "https://example.org/thing"
	fixture, read := endless_fixture(2 * TEST_MAX)
	ft := NewFixtureTransport(map[string]Fixture{given: fixture})
	cache_dir := t.TempDir()
	client := &http.Client{Transport: &FileCachingRequest{Dir: cache_dir, Next: ft, Allow: allow_any}}

	_, err := Download(client, given, nil, TEST_MAX)
	assert.ErrorIs(t, err, ErrTooLarge)
	assert.Equal(t, int64(0), read.Load(), "the body is not read")
	assert.Empty(t, dir_entries(t, cache_dir))
}

func TestDownload__lying_content_length(t *testing.T) {
	given := "https://example.org/thing"
	fixture, read := endless_fixture(100)
	ft := NewFixtureTransport(map[string]Fixture{given: fixture})

	for _, cache_dir := range []string{"", t.TempDir()} {
		read.Store(0)
		client := &http.Client{Transport: &FileCachingRequest{Dir: cache_dir, Next: ft, Allow: allow_any}}
		_, err := Download(client, given, nil, TEST_MAX)
		assert.ErrorIs(t, err, ErrTooLarge)
		assert.LessOrEqual(t, read.Load(), 2*TEST_MAX, "reading stops near the maximum")
		if cache_dir != "" {
			assert.Empty(t, dir_entries(t, cache_dir))
		}
	}
}

func TestDownload__at_maximum(t *testing.T) {
	srv := chunked_server(t, TEST_MAX)
	cache_dir := t.TempDir()
	client := &http.Client{Transport: &FileCachingRequest{Dir: cache_dir, Next: DefaultTransport(), Allow: allow_any}}

	actual, err := Download(client, srv.URL+"/thing", nil, TEST_MAX)
	assert.NoError(t, err)
	assert.Len(t, actual.Bytes, int(TEST_MAX))
	assert.Len(t, dir_entries(t, cache_dir), 1)
}

// an entry cached under a larger maximum is not served under a smaller one.
func TestDownload__cached_entry_over_maximum(t *testing.T) {
	srv := chunked_server(t, 2048)
	client := &http.Client{Transport: &FileCachingRequest{Dir: t.TempDir(), Next: DefaultTransport(), Allow: allow_any}}

	_, err := Download(client, srv.URL+"/thing", nil, TEST_MAX)
	assert.NoError(t, err)

	_, err = Download(client, srv.URL+"/thing", nil, 1024)
	assert.ErrorIs(t, err, ErrTooLarge)
}

func TestDownload__maximum_required(t *testing.T) {
	ft := NewFixtureTransport(map[string]Fixture{})
	client := &http.Client{Transport: ft}
	for _, given := range []int64{0, -1} {
		_, err := Download(client, "https://example.org/thing", nil, given)
		assert.Error(t, err)
		assert.Error(t, DownloadFile(client, "https://example.org/thing", filepath.Join(t.TempDir(), "f"), nil, given, nil))
	}
	assert.Empty(t, ft.Requested())
}

// a request made without a maximum, outside `Download`, is not cached.
func TestFileCachingRequest__no_maximum_not_cached(t *testing.T) {
	srv, _ := counting_server(t, 200, "hello")
	cache_dir := t.TempDir()
	client := &http.Client{Transport: &FileCachingRequest{Dir: cache_dir, Next: DefaultTransport(), Allow: allow_any}}

	resp, err := client.Get(srv.URL + "/thing")
	assert.NoError(t, err)
	resp.Body.Close()
	assert.Empty(t, dir_entries(t, cache_dir))
}

func TestDownloadFile__over_maximum_leaves_nothing(t *testing.T) {
	cases := []struct {
		name           string
		content_length int64
	}{
		{"no content length", -1},
		{"lying content length", 100},
		{"content length over the maximum", 2 * TEST_MAX},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			given := "https://example.org/addon.zip"
			fixture, read := endless_fixture(c.content_length)
			client := &http.Client{Transport: NewFixtureTransport(map[string]Fixture{given: fixture})}
			dir := t.TempDir()

			err := DownloadFile(client, given, filepath.Join(dir, "addon.zip"), nil, TEST_MAX, nil)
			assert.ErrorIs(t, err, ErrTooLarge)
			assert.ErrorContains(t, err, given)
			assert.Empty(t, dir_entries(t, dir))
			assert.LessOrEqual(t, read.Load(), 2*TEST_MAX)
			if c.content_length > TEST_MAX {
				assert.Equal(t, int64(0), read.Load(), "the body is not read")
			}
		})
	}
}

func TestDownloadFile__at_maximum(t *testing.T) {
	srv := chunked_server(t, TEST_MAX)
	dest := filepath.Join(t.TempDir(), "addon.zip")

	assert.NoError(t, DownloadFile(&http.Client{}, srv.URL+"/addon.zip", dest, nil, TEST_MAX, nil))
	info, err := os.Stat(dest)
	assert.NoError(t, err)
	assert.Equal(t, TEST_MAX, info.Size())
}

func TestDownloadFile__progress(t *testing.T) {
	const size = 200_000
	sized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(size))
		w.Write(make([]byte, size))
	}))
	defer sized.Close()
	cases := []struct {
		label    string
		url      string
		size     int64
		expected int64 // the total told
	}{
		{"size known", sized.URL, size, size},
		{"size not known", chunked_server(t, TEST_MAX).URL, TEST_MAX, 0},
	}
	for _, c := range cases {
		done, calls := int64(0), 0
		err := DownloadFile(&http.Client{}, c.url+"/addon.zip", filepath.Join(t.TempDir(), "a"), nil, max(size, TEST_MAX), func(d, total int64) {
			assert.Greater(t, d, done, c.label)
			assert.Equal(t, c.expected, total, c.label)
			done = d
			calls++
		})
		assert.NoError(t, err, c.label)
		assert.Equal(t, c.size, done, c.label)
		assert.Positive(t, calls, c.label)
	}
}

func TestFormatSize(t *testing.T) {
	cases := []struct {
		given    int64
		expected string
	}{
		{50 << 20, "50 MiB"},
		{1 << 30, "1 GiB"},
		{1 << 10, "1 KiB"},
		{1500, "1.5 KiB"},
		{1572864, "1.5 MiB"},
		{1023, "1023 bytes"},
		{0, "0 bytes"},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, FormatSize(c.given))
	}
}
