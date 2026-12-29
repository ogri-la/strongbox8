package core

import (
	"bw/http_utils"
	"fmt"
	"log/slog"
)

// downloads files on the app's behalf.
// swap the app's implementation to control responses during testing.
// every request takes `max_size`, the largest body it accepts in bytes. a larger body is an
// error wrapping `http_utils.ErrTooLarge`.
type IDownloader interface {
	Download(app *App, url string, headers map[string]string, max_size int64) (*http_utils.ResponseWrapper, error)
	DownloadFile(app *App, url string, output_path string, max_size int64, on_progress http_utils.ProgressFn) error
}

type HTTPDownloader struct{}

var _ IDownloader = (*HTTPDownloader)(nil)

// --- convenience. wraps whatever Downloader the app has set to avoid passing the `app` around.

func (app *App) Download(url string, headers map[string]string, max_size int64) (*http_utils.ResponseWrapper, error) {
	return app.Downloader.Download(app, url, headers, max_size)
}

func (app *App) DownloadFile(url string, output_path string, max_size int64, on_progress http_utils.ProgressFn) error {
	return app.Downloader.DownloadFile(app, url, output_path, max_size, on_progress)
}

// --- actual IDownloader implementation that wraps the lower level bw.http_utils

func (d *HTTPDownloader) Download(app *App, url string, headers map[string]string, max_size int64) (*http_utils.ResponseWrapper, error) {
	slog.Debug("downloading", "url", url)
	return http_utils.Download(app.HTTPClient, url, headers, max_size)
}

func (d *HTTPDownloader) DownloadFile(app *App, url string, output_path string, max_size int64, on_progress http_utils.ProgressFn) error {
	slog.Info("downloading file", "url", url, "local", output_path)
	return http_utils.DownloadFile(app.HTTPClient, url, output_path, nil, max_size, on_progress)
}

// --- test downloaders

// returns an error when `resp` holds a body larger than `max_size`, as the HTTP downloader would.
func check_test_response(url string, resp *http_utils.ResponseWrapper, max_size int64) error {
	if max_size <= 0 {
		return fmt.Errorf("programming error: a request needs a positive maximum size, not %d", max_size)
	}
	if resp != nil && int64(len(resp.Bytes)) > max_size {
		return fmt.Errorf("%w: '%s' is over %s", http_utils.ErrTooLarge, url, http_utils.FormatSize(max_size))
	}
	return nil
}

// --- dummy IDownloader implementation to control responses during testing

type DummyDownloader struct {
	Response *http_utils.ResponseWrapper
	Error    error
}

var _ IDownloader = (*DummyDownloader)(nil)

// returns a `DummyDownloader` that fails every request with the given `err`.
func MakeDummyDownloaderError(err error) *DummyDownloader {
	return &DummyDownloader{Error: err}
}

// returns a `DummyDownloader` that answers every `Download` request with `resp`.
// `DownloadFile` writes nothing and returns nil.
func MakeDummyDownloader(resp *http_utils.ResponseWrapper) *DummyDownloader {
	return &DummyDownloader{Response: resp}
}

func (d *DummyDownloader) Download(app *App, url string, headers map[string]string, max_size int64) (*http_utils.ResponseWrapper, error) {
	empty_response := &http_utils.ResponseWrapper{}
	if d.Error != nil {
		return empty_response, d.Error
	}
	if d.Response == nil {
		d.Response = empty_response
	}
	if err := check_test_response(url, d.Response, max_size); err != nil {
		return empty_response, err
	}
	return d.Response, nil
}

func (d *DummyDownloader) DownloadFile(app *App, url string, output_path string, max_size int64, on_progress http_utils.ProgressFn) error {
	if d.Error != nil {
		return d.Error
	}
	return check_test_response(url, nil, max_size)
}

// --- IDownloader implementation that answers each URL differently

// a `DummyDownloader` answers every request the same way.
// this one matches the requested URL against `ResponseMap`, which suits code that makes
// more than one request.
// a URL that is not in the map is an error, so a test fails loudly rather than seeing an
// empty response.
type MapDownloader struct {
	ResponseMap map[string]*http_utils.ResponseWrapper

	// every URL requested, in order, for asserting on what was and wasn't fetched.
	RequestedURLList []string

	// the maximum size given with each request in `RequestedURLList`.
	RequestedMaxList []int64
}

var _ IDownloader = (*MapDownloader)(nil)

// returns a `MapDownloader` that answers requests using `response_map`.
func MakeMapDownloader(response_map map[string]*http_utils.ResponseWrapper) *MapDownloader {
	return &MapDownloader{
		ResponseMap:      response_map,
		RequestedURLList: []string{},
		RequestedMaxList: []int64{},
	}
}

// returns a `MapDownloader` that answers requests with the given `body_map` of URL to
// response body.
func MakeMapDownloaderBytes(body_map map[string][]byte) *MapDownloader {
	response_map := map[string]*http_utils.ResponseWrapper{}
	for url, body := range body_map {
		response_map[url] = &http_utils.ResponseWrapper{Bytes: body, Text: string(body)}
	}
	return MakeMapDownloader(response_map)
}

func (d *MapDownloader) Download(app *App, url string, headers map[string]string, max_size int64) (*http_utils.ResponseWrapper, error) {
	empty_response := &http_utils.ResponseWrapper{}
	d.RequestedURLList = append(d.RequestedURLList, url)
	d.RequestedMaxList = append(d.RequestedMaxList, max_size)
	resp, present := d.ResponseMap[url]
	if !present {
		return empty_response, fmt.Errorf("no response configured for url: %s", url)
	}
	if err := check_test_response(url, resp, max_size); err != nil {
		return empty_response, err
	}
	return resp, nil
}

func (d *MapDownloader) DownloadFile(app *App, url string, output_path string, max_size int64, on_progress http_utils.ProgressFn) error {
	d.RequestedURLList = append(d.RequestedURLList, url)
	d.RequestedMaxList = append(d.RequestedMaxList, max_size)
	resp, present := d.ResponseMap[url]
	if !present {
		return fmt.Errorf("no response configured for url: %s", url)
	}
	return check_test_response(url, resp, max_size)
}
