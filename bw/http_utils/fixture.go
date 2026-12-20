package http_utils

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
)

// a canned response for a URL.
type Fixture struct {
	Status int // zero is 200
	Body   []byte
	Header http.Header

	// when set, the body is read from a new reader for each request instead of `Body`.
	Stream func() io.Reader

	// the declared `Content-Length`. zero is the length of `Body`, or unknown for `Stream`.
	ContentLength int64
}

// a `http.RoundTripper` that answers requests from fixtures keyed by exact URL, for tests.
// it never touches the network: a request for a URL without a fixture fails and is
// recorded in `Unrouted`, so a test can fail on any request it did not expect.
// fixtures can be added or replaced while requests are being made, to simulate a host
// changing, such as a new release being published.
type FixtureTransport struct {
	mu        sync.Mutex
	routes    map[string]Fixture // URL => response
	requested []string
	headers   []http.Header // the headers of each request in `requested`
	unrouted  []string
}

var _ http.RoundTripper = (*FixtureTransport)(nil)

// returns a `FixtureTransport` answering from `routes`, URL => response.
func NewFixtureTransport(routes map[string]Fixture) *FixtureTransport {
	ft := &FixtureTransport{routes: map[string]Fixture{}}
	for url, fixture := range routes {
		ft.routes[url] = fixture
	}
	return ft
}

// adds or replaces the fixture for `url`.
func (ft *FixtureTransport) Set(url string, fixture Fixture) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.routes[url] = fixture
}

// returns every URL requested so far, in order.
func (ft *FixtureTransport) Requested() []string {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return slices.Clone(ft.requested)
}

// returns the headers of every request so far, in the order of `Requested`.
func (ft *FixtureTransport) RequestHeaders() []http.Header {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return slices.Clone(ft.headers)
}

// returns every URL requested so far that had no fixture, in order.
func (ft *FixtureTransport) Unrouted() []string {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return slices.Clone(ft.unrouted)
}

func (ft *FixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	url := req.URL.String()

	ft.mu.Lock()
	ft.requested = append(ft.requested, url)
	ft.headers = append(ft.headers, req.Header.Clone())
	fixture, present := ft.routes[url]
	if !present {
		ft.unrouted = append(ft.unrouted, url)
	}
	ft.mu.Unlock()

	if !present {
		return nil, fmt.Errorf("no fixture for url: %s", url)
	}

	status := fixture.Status
	if status == 0 {
		status = http.StatusOK
	}
	header := fixture.Header
	if header == nil {
		header = http.Header{}
	}
	var body io.Reader = bytes.NewReader(fixture.Body)
	content_length := int64(len(fixture.Body))
	if fixture.Stream != nil {
		body = fixture.Stream()
		content_length = -1
	}
	if fixture.ContentLength != 0 {
		content_length = fixture.ContentLength
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header.Clone(),
		Body:          io.NopCloser(body),
		ContentLength: content_length,
		Request:       req,
	}, nil
}
