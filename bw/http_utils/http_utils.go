// HTTP requests with an on-disk response cache.
// use `Download` for a request whose body is wanted in memory, and `DownloadFile` to
// stream a response straight to disk.
// caching is applied by installing `FileCachingRequest` as a client's transport.
package http_utils

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// how long a cached response is used before it is fetched again.
const DEFAULT_CACHE_MAX_AGE = 1 * time.Hour

// how long a cached response is kept after it was stored or last confirmed by its host.
// much longer than it is used without asking, so its host can say it has not changed.
const CACHE_KEEP_AGE = 30 * 24 * time.Hour

// sent with every request. set it with `SetUserAgent`.
var user_agent = "bw/unreleased (https://github.com/ogri-la/strongbox)"

// sets the User-Agent sent with every request to "name/version (url)".
func SetUserAgent(name string, version string, url string) {
	user_agent = fmt.Sprintf("%s/%s (%s)", name, version, url)
}

// returns the User-Agent sent with every request.
func UserAgent() string {
	return user_agent
}

// convenience wrapper around a `http.Response`.
type ResponseWrapper struct {
	*http.Response
	Bytes []byte
	Text  string
}

// logs whether the HTTP request's underlying TCP connection was re-used.
func trace_context(ctx context.Context) context.Context {
	client_tracer := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			slog.Debug("HTTP connection reuse", "reused", info.Reused, "remote", info.Conn.RemoteAddr())
		},
	}
	return httptrace.WithClientTrace(ctx, client_tracer)
}

// returns a transport that gives up on hosts that do not connect or respond in time.
// there is no overall deadline: large files take as long as they take.
func DefaultTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = 10 * time.Second
	t.ResponseHeaderTimeout = 30 * time.Second
	return t
}

// --- size caps

// returned, wrapped, when a response body is larger than the caller's maximum.
var ErrTooLarge = errors.New("response is larger than allowed")

// returns `n` bytes as a size to show the user, with at most one decimal place:
// "50 MiB", "1.5 KiB", "900 bytes".
func FormatSize(n int64) string {
	for _, unit := range []struct {
		size int64
		name string
	}{{1 << 30, "GiB"}, {1 << 20, "MiB"}, {1 << 10, "KiB"}} {
		if n >= unit.size {
			size := strconv.FormatFloat(float64(n)/float64(unit.size), 'f', 1, 64)
			return strings.TrimSuffix(size, ".0") + " " + unit.name
		}
	}
	return fmt.Sprintf("%d bytes", n)
}

// returns the error for a response from `raw_url` larger than `max_size` bytes.
func too_large(raw_url string, max_size int64) error {
	return fmt.Errorf("%w: '%s' is over %s", ErrTooLarge, raw_url, FormatSize(max_size))
}

// a context key carrying the largest response body a request accepts.
type max_bytes_key struct{}

// returns `ctx` carrying `max_size`, the largest response body the request accepts.
func with_max_bytes(ctx context.Context, max_size int64) context.Context {
	return context.WithValue(ctx, max_bytes_key{}, max_size)
}

// returns the largest response body the request with `ctx` accepts, and false when no
// maximum was given.
func max_bytes(ctx context.Context) (int64, bool) {
	max_size, ok := ctx.Value(max_bytes_key{}).(int64)
	return max_size, ok && max_size > 0
}

// returns an error when `resp` declares a body larger than `max_size`, without reading it.
func check_content_length(resp *http.Response, raw_url string, max_size int64) error {
	if resp.ContentLength > max_size {
		return too_large(raw_url, max_size)
	}
	return nil
}

// returns all of `r`, reading at most `max_size`+1 bytes. more than `max_size` bytes is an error
// wrapping `ErrTooLarge`.
func read_capped(r io.Reader, raw_url string, max_size int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max_size+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max_size {
		return nil, too_large(raw_url, max_size)
	}
	return b, nil
}

// returns an error for a maximum that is not positive: every request is bounded.
func check_max(max_size int64) error {
	if max_size <= 0 {
		return fmt.Errorf("programming error: a request needs a positive maximum size, not %d", max_size)
	}
	return nil
}

// --- caching

// a context key marking a request whose response must not be cached.
type no_cache_key struct{}

// returns `ctx` marked so `FileCachingRequest` neither reads nor writes the cache.
func NoCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, no_cache_key{}, true)
}

// returns `true` when `ctx` was marked with `NoCache`.
func is_no_cache(ctx context.Context) bool {
	val, _ := ctx.Value(no_cache_key{}).(bool)
	return val
}

// returns the scheme, host and port of `u`, the parts `Allow` checks.
func url_origin(u *url.URL) string {
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String() // "https://cdn.example.org"
}

// what is known of an earlier response: the `ETag` its host sent, and the origin of that host.
type validator struct {
	ETag   string `json:"etag"`
	Origin string `json:"origin"` // "https://cdn.example.org"
}

// a context key carrying the `validator` a request is made with.
type validator_key struct{}

// returns `ctx` carrying `v`, so the request asks whether the response it describes changed.
func with_validator(ctx context.Context, v validator) context.Context {
	return context.WithValue(ctx, validator_key{}, v)
}

// returns `req` asking whether the response has changed, when its context carries an `ETag`
// from the host of `req`. an `ETag` is never sent to another host.
func ask_if_changed(req *http.Request) *http.Request {
	v, _ := req.Context().Value(validator_key{}).(validator)
	if v.ETag == "" || v.Origin != url_origin(req.URL) {
		return req
	}
	req = req.Clone(req.Context())
	req.Header.Set("If-None-Match", v.ETag)
	return req
}

// returns a path to the given `cache_key` in the cache directory `dir`.
func cache_path(dir string, cache_key string) string {
	return filepath.Join(dir, cache_key) // "/path/to/cache/711f20df1f76da140218e51445a6fc47"
}

// returns a cache key unique to the given `req` URL, including its query parameters.
// the key is an MD5 hash, so it is safe to use as a filename, suffixed by request type so
// each type can expire on its own schedule.
// the URL is hashed as-is: inconsistent casing or parameter order causes cache misses.
func make_cache_key(req *http.Request) string {
	key := req.URL.String()
	md5sum := md5.Sum([]byte(key))
	cache_key := hex.EncodeToString(md5sum[:]) // fb9f36f59023fbb3681a895823ae9ba0
	if strings.HasPrefix(req.URL.Path, "/search") {
		return cache_key + "-search" // fb9f36f59023fbb3681a895823ae9ba0-search
	}
	if strings.HasSuffix(req.URL.Path, ".zip") {
		return cache_key + "-zip"
	}
	if strings.HasSuffix(req.URL.Path, "/release.json") {
		return cache_key + "-release.json"
	}
	return cache_key
}

// reads the cached response as if it were the result of `httputil.DumpResponse`,
// a status code, followed by a series of headers, followed by the response body.
// the entry is read into memory so no file handle outlives the call.
func read_cache_entry(dir string, cache_key string) (*http.Response, error) {
	b, err := os.ReadFile(cache_path(dir, cache_key))
	if err != nil {
		return nil, err
	}
	return http.ReadResponse(bufio.NewReader(bytes.NewReader(b)), nil)
}

// returns `true` when the cache entry at `path` was written `max_age` or more before
// `now`, or cannot be inspected.
func cache_expired(path string, max_age time.Duration, now time.Time) bool {
	stat, err := os.Stat(path)
	if err != nil {
		return true
	}
	return now.Sub(stat.ModTime()) >= max_age
}

// deletes every file in the cache directory `dir`, leaving the directory.
// returns the number of files deleted. a file that cannot be deleted does not stop the
// others, and is in the error returned.
// a missing cache directory is not an error, there is nothing to clear.
func ClearCache(dir string) (int, error) {
	entry_list, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cleared := 0
	err_list := []error{}
	for _, entry := range entry_list {
		if entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			err_list = append(err_list, err)
			continue
		}
		cleared++
	}
	return cleared, errors.Join(err_list...)
}

// deletes every cache entry in `dir` written `max_age` or more before `now`.
// returns the number of entries deleted.
// a missing cache directory is not an error, there is nothing to prune.
func PruneCache(dir string, max_age time.Duration, now time.Time) (int, error) {
	entry_list, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	pruned := 0
	for _, entry := range entry_list {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if cache_expired(path, max_age, now) {
			if err := os.Remove(path); err != nil {
				return pruned, err
			}
			pruned++
		}
	}
	return pruned, nil
}

// sets the mode of the cache directory `dir` to `0o700`, so only the user can read it.
// a missing directory is not an error: it is created private when first written.
func SecureCacheDir(dir string) error {
	err := os.Chmod(dir, 0o700)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// a `http.RoundTripper` that caches successful responses on disk for `MaxAge`.
// set it as a `http.Client`'s transport to cache that client's requests.
type FileCachingRequest struct {
	Dir    string               // the cache directory. empty disables caching.
	MaxAge time.Duration        // zero is `DEFAULT_CACHE_MAX_AGE`
	Next   http.RoundTripper    // makes the real requests. nil refuses every request
	Now    func() time.Time     // nil is `time.Now`
	Allow  func(*url.URL) error // checks each requested URL and redirect target. nil refuses every request

	// entries written before this time are expired whatever their age, see `Expire`.
	expired_before atomic.Pointer[time.Time]
}

func (x *FileCachingRequest) max_age() time.Duration {
	if x.MaxAge == 0 {
		return DEFAULT_CACHE_MAX_AGE
	}
	return x.MaxAge
}

func (x *FileCachingRequest) now() time.Time {
	if x.Now == nil {
		return time.Now()
	}
	return x.Now()
}

// expires every entry now in the cache, so each is asked for again once.
// nothing is deleted: an entry its host says has not changed is used again.
func (x *FileCachingRequest) Expire() {
	now := x.now()
	x.expired_before.Store(&now)
}

// returns when the cache entry at `path` was stored or last confirmed, and whether it may be
// used without asking its host.
func (x *FileCachingRequest) entry_age(path string) (time.Time, bool) {
	stat, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	written := stat.ModTime()
	before := x.expired_before.Load()
	return written, x.now().Sub(written) < x.max_age() && (before == nil || !written.Before(*before))
}

// limit global concurrent HTTP requests
var HTTPSem = make(chan int, 50)

func take_http_token() {
	HTTPSem <- 1
}

func release_http_token() {
	<-HTTPSem
}

// the most redirects followed for one request.
const MAX_REDIRECTS = 10

// returns `true` for the status codes of a redirect that is followed.
func is_redirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// a missing `Allow` is a wiring defect and refuses the request.
func (x *FileCachingRequest) allow(u *url.URL) error {
	if x.Allow == nil {
		return fmt.Errorf("%w: %s: no egress check is configured", ErrEgressRefused, u.Redacted())
	}
	return x.Allow(u)
}

// the response header a cache entry records each redirect target's origin in, so a cached
// read checks them against `Allow` as the real request did.
// only the scheme, host and port are recorded: a path or query may hold a signed token.
const cache_via_header = "X-Bw-Cache-Via"

// returns nil when each redirect origin recorded in the cached response `resp` is allowed.
func (x *FileCachingRequest) allow_cached(resp *http.Response) error {
	for _, origin := range resp.Header.Values(cache_via_header) {
		u, err := url.Parse(origin)
		if err != nil {
			return err
		}
		if err := x.allow(u); err != nil {
			return err
		}
	}
	return nil
}

// returns the validator of the cached response to `u`. its `ETag` belongs to the last host the
// request was redirected to.
func cached_validator(u *url.URL, resp *http.Response) validator {
	origin := url_origin(u)
	if via := resp.Header.Values(cache_via_header); len(via) > 0 {
		origin = via[len(via)-1]
	}
	return validator{ETag: resp.Header.Get("ETag"), Origin: origin}
}

// returns `true` when `resp` is a host refusing a request because too many were made.
func is_rate_limited(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		return true
	case http.StatusForbidden: // GitHub's API
		return resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != ""
	}
	return false
}

// returns the GET request for the redirect target `target` of `req`.
// only `Accept` and `User-Agent` are carried, so no header the caller set for one host
// reaches another. credentials are added by the transport, per host.
func redirect_request(req *http.Request, target *url.URL) (*http.Request, error) {
	next_req, err := http.NewRequestWithContext(req.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	for _, header := range []string{"Accept", "User-Agent"} {
		if val := req.Header.Get(header); val != "" {
			next_req.Header.Set(header, val)
		}
	}
	return next_req, nil
}

// makes `req` through `Next`, following up to `MAX_REDIRECTS` redirects, and returns the
// final response with the redirect targets in the order they were requested.
// each redirect target is checked with `Allow` before it is requested.
// a missing `Next` is a wiring defect and refuses the request.
func (x *FileCachingRequest) follow(req *http.Request) (*http.Response, []*url.URL, error) {
	if x.Next == nil {
		return nil, nil, fmt.Errorf("%w: %s: no transport is configured", ErrEgressRefused, req.URL.Redacted())
	}
	hop_list := []*url.URL{}
	resp, err := x.Next.RoundTrip(ask_if_changed(req))
	for err == nil && is_redirect(resp.StatusCode) {
		resp.Body.Close()
		if len(hop_list) == MAX_REDIRECTS {
			return nil, nil, fmt.Errorf("too many redirects: %s", req.URL.Redacted())
		}
		target, loc_err := resp.Location()
		if loc_err != nil {
			return nil, nil, fmt.Errorf("redirected without a location: %w", loc_err)
		}
		if err := x.allow(target); err != nil {
			return nil, nil, err
		}
		slog.Debug("request redirected", "requested-url", req.URL.Redacted(), "redirected-to", target.Redacted())
		next_req, req_err := redirect_request(req, target)
		if req_err != nil {
			return nil, nil, req_err
		}
		hop_list = append(hop_list, target)
		req = next_req
		resp, err = x.Next.RoundTrip(ask_if_changed(req))
	}
	return resp, hop_list, err
}

// writes `b` to the cache entry `path` in `dir`, readable only by the user.
// an existing entry is replaced, whatever its mode.
func write_cache_entry(dir string, path string, b []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.part")
	if err != nil {
		return err
	}
	_, write_err := tmp.Write(b)
	close_err := tmp.Close()
	if err := errors.Join(write_err, close_err); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// serves `req` from the on-disk cache when a fresh entry exists, otherwise makes the real
// request.
// an expired entry with an `ETag` is served, and is fresh again, when its host says it has not
// changed. an expired entry is also served when its host refuses the request because its
// request limit is reached: an old answer is more use than none.
// the URL is checked with `Allow` before the cache is read, so an entry for a URL that is
// no longer allowed is not served.
// redirects are followed here and the final response is stored under the original cache
// key, so a redirected file such as a `release.json` still caches. the entry records each
// redirect target's origin, and is not served when one is no longer allowed.
// error responses, non-2xx responses, requests marked with `NoCache` or with the header
// `Cache-Control: no-store`, and requests without a maximum size are never cached. a body to cache is read within the request's maximum,
// see `Download`, so the cache never holds more than the caller allowed.
// a failure to write the cache is logged, not returned: the response is still usable.
// concurrent real requests are capped at 50.
func (x *FileCachingRequest) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := x.allow(req.URL); err != nil {
		return nil, err
	}
	max_size, has_max := max_bytes(req.Context())
	caching := x.Dir != "" && !is_no_cache(req.Context()) && req.Header.Get("Cache-Control") != "no-store" && has_max
	cache_key := make_cache_key(req)           // "711f20df1f76da140218e51445a6fc47"
	cache_path := cache_path(x.Dir, cache_key) // "/path/to/cache/711f20df1f76da140218e51445a6fc47"

	var stored *http.Response // the expired entry, if there is one
	var written time.Time
	if caching {
		cached_resp, err := read_cache_entry(x.Dir, cache_key)
		if err == nil {
			when, fresh := x.entry_age(cache_path)
			if allow_err := x.allow_cached(cached_resp); allow_err != nil {
				slog.Debug("HTTP GET cache entry not served", "url", req.URL.Redacted(), "error", allow_err)
			} else if fresh {
				slog.Debug("HTTP GET cache HIT", "url", req.URL.Redacted(), "cache-path", cache_path)
				cached_resp.Header.Del(cache_via_header)
				return cached_resp, nil
			} else {
				req = req.WithContext(with_validator(req.Context(), cached_validator(req.URL, cached_resp)))
				cached_resp.Header.Del(cache_via_header)
				stored, written = cached_resp, when
			}
		}
	}
	slog.Debug("HTTP GET cache MISS", "url", req.URL.Redacted(), "caching", caching)

	take_http_token()
	defer release_http_token()

	resp, hop_list, err := x.follow(req)
	if err != nil {
		return nil, err
	}
	resp.Header.Del(cache_via_header)

	if stored != nil && resp.StatusCode == http.StatusNotModified {
		slog.Debug("HTTP GET not modified", "url", req.URL.Redacted(), "cache-path", cache_path)
		resp.Body.Close()
		now := x.now()
		if err := os.Chtimes(cache_path, now, now); err != nil {
			slog.Warn("failed to stamp cache file", "error", err)
		}
		return stored, nil
	}
	if stored != nil && is_rate_limited(resp) {
		slog.Warn("the host's request limit is reached, using its last response", "url", req.URL.Redacted(), "status", resp.StatusCode, "age", x.now().Sub(written).Round(time.Minute).String())
		resp.Body.Close()
		return stored, nil
	}

	if !caching || resp.StatusCode > 299 {
		return resp, nil
	}

	if err := check_content_length(resp, req.URL.Redacted(), max_size); err != nil {
		resp.Body.Close()
		return nil, err
	}
	body, err := read_capped(resp.Body, req.URL.Redacted(), max_size)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))

	for _, hop := range hop_list {
		resp.Header.Add(cache_via_header, url_origin(hop))
	}
	dumped_bytes, err := httputil.DumpResponse(resp, true)
	resp.Header.Del(cache_via_header)
	if err != nil {
		slog.Warn("failed to dump response to bytes", "error", err)
		return resp, nil
	}

	if err := write_cache_entry(x.Dir, cache_path, dumped_bytes); err != nil {
		slog.Warn("failed to write cache file", "error", err)
		return resp, nil
	}
	// an entry's age is its modification time, so it is stamped with the same clock
	// `cache_expired` reads
	now := x.now()
	if err := os.Chtimes(cache_path, now, now); err != nil {
		slog.Warn("failed to stamp cache file", "error", err)
	}

	cached_resp, err := read_cache_entry(x.Dir, cache_key)
	if err != nil {
		slog.Warn("failed to read cache file", "error", err)
		return resp, nil
	}
	cached_resp.Header.Del(cache_via_header)
	return cached_resp, nil
}

// --- requests

// fetches `url` with the given `client` and reads the whole body into memory.
// a body larger than `max_size` bytes, counted as it arrives, is an error wrapping
// `ErrTooLarge`, as is a declared `Content-Length` larger than `max_size`.
// a non-2xx response is not an error, check `ResponseWrapper.StatusCode`.
// caching depends on the client's transport, see `FileCachingRequest`.
func Download(client *http.Client, url string, headers map[string]string, max_size int64) (*ResponseWrapper, error) {
	slog.Debug("HTTP GET", "url", url)
	empty_response := &ResponseWrapper{}
	if err := check_max(max_size); err != nil {
		return empty_response, err
	}

	req, err := http.NewRequestWithContext(with_max_bytes(trace_context(context.Background()), max_size), http.MethodGet, url, nil)
	if err != nil {
		return empty_response, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", user_agent)
	for header, header_val := range headers {
		req.Header.Set(header, header_val)
	}

	resp, err := client.Do(req)
	if err != nil {
		return empty_response, fmt.Errorf("failed to fetch '%s': %w", url, err)
	}
	defer resp.Body.Close()

	if err := check_content_length(resp, url, max_size); err != nil {
		return empty_response, err
	}
	content_bytes, err := read_capped(resp.Body, url, max_size)
	if errors.Is(err, ErrTooLarge) {
		return empty_response, err
	}
	if err != nil {
		return empty_response, fmt.Errorf("failed to read response body: %w", err)
	}

	return &ResponseWrapper{
		Response: resp,
		Bytes:    content_bytes,
		Text:     string(content_bytes),
	}, nil
}

// what is known of a downloaded file, kept in the cache directory so the file is only
// downloaded again when it has changed.
type file_record struct {
	validator
	SHA256 string `json:"sha256"`
}

// returns the hash of the file at `path`, as `file_record.SHA256` holds it.
func hash_file(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// returns the path of the record of the file `req` downloads, or "" when `client` does not cache.
func file_record_path(client *http.Client, req *http.Request) string {
	caching, ok := client.Transport.(*FileCachingRequest)
	if !ok || caching.Dir == "" {
		return ""
	}
	return cache_path(caching.Dir, make_cache_key(req)+"-file")
}

// returns the record at `record_path` when it describes the file at `path` as it is now.
// a file that is missing or was altered has none, and is downloaded in full.
func read_file_record(record_path string, path string) (file_record, bool) {
	record := file_record{}
	b, err := os.ReadFile(record_path)
	if err != nil || json.Unmarshal(b, &record) != nil || record.ETag == "" {
		return file_record{}, false
	}
	hash, err := hash_file(path)
	return record, err == nil && hash == record.SHA256
}

// records the file with the hash `hash` downloaded as `resp`, or removes an earlier record when
// its host sent no `ETag`. a failure is logged: the file is still usable.
func write_file_record(record_path string, resp *http.Response, hash string) {
	etag := resp.Header.Get("ETag")
	if etag == "" || resp.Request == nil {
		os.Remove(record_path)
		return
	}
	// the request answered is the last redirect's
	b, err := json.Marshal(file_record{validator{ETag: etag, Origin: url_origin(resp.Request.URL)}, hash})
	if err == nil {
		err = write_cache_entry(filepath.Dir(record_path), record_path, b)
	}
	if err != nil {
		slog.Warn("failed to record downloaded file", "error", err)
	}
}

// told how many bytes of a download have arrived, and how many there are, or 0 when the host does not
// say. called as each block arrives, so often.
type ProgressFn func(done int64, total int64)

// a writer that counts what is written to it and tells `fn`.
type progress_writer struct {
	done, total int64
	fn          ProgressFn
}

func (pw *progress_writer) Write(b []byte) (int, error) {
	pw.done += int64(len(b))
	pw.fn(pw.done, pw.total)
	return len(b), nil
}

// streams `url` to `output_path` with the given `client`, bypassing any response cache.
// when `output_path` is still as an earlier download of `url` left it and its host says it has
// not changed, it is kept and its modification time is set to now.
// the body is written to a temporary file beside `output_path` and renamed into place
// only once complete, so a failure never leaves a partial file and never touches an
// existing `output_path`.
// a body larger than `max_size` bytes, counted as it arrives, is an error wrapping
// `ErrTooLarge`, as is a declared `Content-Length` larger than `max_size`.
// `on_progress` is told as the body arrives. a file that is kept is told as all of it at once. nil
// tells nobody.
// returns an error on any non-200 response.
func DownloadFile(client *http.Client, url string, output_path string, headers map[string]string, max_size int64, on_progress ProgressFn) error {
	if on_progress == nil {
		on_progress = func(int64, int64) {}
	}
	slog.Debug("HTTP GET file", "url", url, "output-path", output_path)
	if err := check_max(max_size); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(NoCache(trace_context(context.Background())), http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", user_agent)
	for header, header_val := range headers {
		req.Header.Set(header, header_val)
	}

	record_path := file_record_path(client, req)
	record, recorded := read_file_record(record_path, output_path)
	if recorded {
		req = req.WithContext(with_validator(req.Context(), record.validator))
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch '%s': %w", url, err)
	}
	defer resp.Body.Close()

	if recorded && resp.StatusCode == http.StatusNotModified {
		slog.Debug("file not modified", "url", url, "output-path", output_path)
		now := time.Now()
		os.Chtimes(record_path, now, now) // still in use, so not pruned
		if err := os.Chtimes(output_path, now, now); err != nil {
			return fmt.Errorf("failed to update '%s': %w", output_path, err)
		}
		if info, err := os.Stat(output_path); err == nil {
			on_progress(info.Size(), info.Size())
		}
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to fetch '%s': HTTP %d", url, resp.StatusCode)
	}
	if err := check_content_length(resp, url, max_size); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(output_path), filepath.Base(output_path)+".*.part")
	if err != nil {
		return fmt.Errorf("failed to create temporary file: %w", err)
	}
	tmp_path := tmp.Name()

	hash := sha256.New()
	progress := &progress_writer{total: max(0, resp.ContentLength), fn: on_progress} // -1 when not known
	written, copy_err := io.Copy(io.MultiWriter(tmp, hash, progress), io.LimitReader(resp.Body, max_size+1))
	if copy_err == nil && written > max_size {
		copy_err = too_large(url, max_size)
	}
	close_err := tmp.Close()
	if copy_err != nil || close_err != nil {
		os.Remove(tmp_path)
		if errors.Is(copy_err, ErrTooLarge) {
			return copy_err
		}
		if copy_err != nil {
			return fmt.Errorf("failed to download '%s': %w", url, copy_err)
		}
		return fmt.Errorf("failed to write '%s': %w", tmp_path, close_err)
	}

	if err := os.Rename(tmp_path, output_path); err != nil {
		os.Remove(tmp_path)
		return fmt.Errorf("failed to move download into place: %w", err)
	}
	if record_path != "" {
		write_file_record(record_path, resp, hex.EncodeToString(hash.Sum(nil)))
	}
	return nil
}
