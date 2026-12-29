package http_utils

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"syscall"
	"time"
)

// how long to wait before each repeat of a failed request. its length is the most repeats made.
var RETRY_WAIT_LIST = []time.Duration{1 * time.Second, 2 * time.Second}

// a `http.RoundTripper` that repeats a request when its connection fails or its host has a
// temporary problem. a decorator: it knows nothing of caching or of where requests may go.
type Retry struct {
	Next http.RoundTripper // makes each attempt. nil refuses every request

	// waits before a repeat, returning an error to give up. nil waits for the duration
	// given or until the request is cancelled.
	Wait func(context.Context, time.Duration) error
}

// waits for `d`, or returns the reason `ctx` was cancelled.
func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// returns `true` for the status codes of a problem that may be gone in a moment.
func is_temporary(status int) bool {
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// returns `true` when `err` is a connection that could not be made, broke or timed out.
// a name that cannot be looked up, or a network or host that cannot be reached, is not one:
// that is what being offline looks like, and repeating every request would only make it slow.
func connection_failed(err error) bool {
	var lookup *net.DNSError
	if errors.As(err, &lookup) || errors.Is(err, context.Canceled) ||
		errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return false
	}
	var op *net.OpError
	var net_err net.Error
	return errors.As(err, &op) ||
		(errors.As(err, &net_err) && net_err.Timeout()) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET)
}

// makes `req`, repeating it after each wait in `RETRY_WAIT_LIST` for as long as it fails in a
// way that may be temporary. returns the last response or error.
// a request with a body is never repeated.
func (x *Retry) RoundTrip(req *http.Request) (*http.Response, error) {
	if x.Next == nil {
		return nil, fmt.Errorf("%w: %s: no transport is configured", ErrEgressRefused, req.URL.Redacted())
	}
	wait_fn := x.Wait
	if wait_fn == nil {
		wait_fn = wait
	}
	resp, err := x.Next.RoundTrip(req)
	for i, d := range RETRY_WAIT_LIST {
		failed := (err != nil && connection_failed(err)) || (err == nil && is_temporary(resp.StatusCode))
		if !failed || req.Body != nil {
			break
		}
		reason := err
		if err == nil {
			reason = fmt.Errorf("HTTP %d", resp.StatusCode)
			resp.Body.Close()
		}
		slog.Info("request failed, trying again", "url", req.URL.Redacted(), "error", reason, "attempt", i+2, "of", len(RETRY_WAIT_LIST)+1)
		if err := wait_fn(req.Context(), d); err != nil {
			return nil, err
		}
		resp, err = x.Next.RoundTrip(req)
	}
	return resp, err
}
