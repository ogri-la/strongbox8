package http_utils

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// the error wrapped by every request refused by an `EgressPolicy`.
var ErrEgressRefused = errors.New("request refused")

// a header and value sent with every request to one host.
// held by pointer in `EgressPolicy`, so printing a policy prints an address and not the
// value.
type credential struct {
	header string
	value  string
}

// where requests may go, and the credentials sent to each host.
// hosts and credentials are added while the application starts and never removed.
// safe for concurrent use.
type EgressPolicy struct {
	mu             sync.RWMutex
	host_set       map[string]bool        // lowercased host names
	credential_map map[string]*credential // lowercased host name => credential
}

// returns a policy that allows no hosts.
func NewEgressPolicy() *EgressPolicy {
	return &EgressPolicy{host_set: map[string]bool{}, credential_map: map[string]*credential{}}
}

// allows requests to each of `host_list`, matched exactly and case-insensitively.
func (p *EgressPolicy) AllowHosts(host_list ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, host := range host_list {
		p.host_set[strings.ToLower(host)] = true
	}
}

// sends `header: value` with every request to `host`, and to no other host.
// panics when `host` already has a credential, or when any argument is empty: credentials
// are registered once, by the application, as it starts.
func (p *EgressPolicy) SetCredential(host string, header string, value string) {
	if host == "" || header == "" || value == "" {
		panic("a credential needs a host, a header and a value")
	}
	host = strings.ToLower(host)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, present := p.credential_map[host]; present {
		panic("a credential is already registered for " + host)
	}
	p.credential_map[host] = &credential{header: http.CanonicalHeaderKey(header), value: value}
}

// returns nil when a request for `u` is allowed, otherwise an error wrapping
// `ErrEgressRefused` that names the URL and the reason.
// a request is allowed when it uses HTTPS on the default port, has no user information
// and names an allowed host.
func (p *EgressPolicy) Check(u *url.URL) error {
	refuse := func(reason string) error {
		return fmt.Errorf("%w: %s: %s", ErrEgressRefused, u.Redacted(), reason)
	}
	switch {
	case u.Scheme != "https":
		return refuse("only HTTPS is allowed")
	case u.User != nil:
		return refuse("credentials in URLs are not allowed")
	case u.Port() != "" && u.Port() != "443":
		return refuse("only the default HTTPS port is allowed")
	}
	host := strings.ToLower(u.Hostname())
	p.mu.RLock()
	allowed := p.host_set[host]
	p.mu.RUnlock()
	if !allowed {
		return refuse(fmt.Sprintf("host %q is not allowed", host))
	}
	return nil
}

// returns the credential for the host of `u`, or nil.
func (p *EgressPolicy) credential_for(u *url.URL) *credential {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.credential_map[strings.ToLower(u.Hostname())]
}

// returns the header names of every registered credential.
func (p *EgressPolicy) credential_headers() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	header_list := []string{"Authorization"}
	for _, c := range p.credential_map {
		header_list = append(header_list, c.header)
	}
	return header_list
}

// a `http.RoundTripper` that makes a request only when `Policy` allows it.
// credentials are attached here and nowhere else: any credential header a caller set is
// removed, and the policy's credential for the request's host is added.
// it does not follow redirects, see `FileCachingRequest`.
type Egress struct {
	Policy *EgressPolicy     // nil refuses every request
	Next   http.RoundTripper // makes the real requests. nil is `http.DefaultTransport`
}

var _ http.RoundTripper = (*Egress)(nil)

// a missing `Policy` is a wiring defect and refuses the request.
func (e *Egress) check(u *url.URL) error {
	if e.Policy == nil {
		return fmt.Errorf("%w: %s: no egress policy is configured", ErrEgressRefused, u.Redacted())
	}
	return e.Policy.Check(u)
}

func (e *Egress) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := e.check(req.URL); err != nil {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, err
	}
	out := req.Clone(req.Context())
	for _, header := range e.Policy.credential_headers() {
		out.Header.Del(header)
	}
	if c := e.Policy.credential_for(req.URL); c != nil {
		out.Header.Set(c.header, c.value)
	}
	if e.Next == nil {
		return http.DefaultTransport.RoundTrip(out)
	}
	return e.Next.RoundTrip(out)
}
