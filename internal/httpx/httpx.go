// Package httpx is the small JSON-over-HTTP client the providers share:
// size-limited responses, retries for rate limits and server errors, and
// errors that never contain credentials.
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
)

// UserAgent is sent with every request.
const UserAgent = "dnsprovider (+https://github.com/ownlabs-dev/dnsprovider)"

// MaxBody is the largest response body read (32 MiB: a large zone at
// Cloudflare in one page).
const MaxBody = 32 << 20

// Client sends requests to one API.
type Client struct {
	Provider string       // for errors: "hetzner", …
	BaseURL  string       // without a trailing slash
	HTTP     *http.Client // nil: a client with a 60 s timeout
	// Auth adds the credentials to a request.
	Auth func(*http.Request)
	// DecodeError turns an error answer (status >= 400) into an error,
	// usually a *dnsprovider.APIError.
	DecodeError func(status int, body []byte) error
	// Attempts per request, at least 1 (default 4). Rate-limited requests
	// are always retried; others only if idempotent.
	Attempts int
	// MaxWait bounds a single wait between attempts (default 30 s).
	MaxWait time.Duration
	// Sleep waits between attempts; tests replace it.
	Sleep func(context.Context, time.Duration) error
}

var defaultHTTP = &http.Client{Timeout: 60 * time.Second}

// Response is a successful answer.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Do sends a request with an optional JSON body and decodes a JSON answer
// into out (if not nil). path may contain a query. GET, PUT and DELETE
// are retried after server errors and network errors; every method is
// retried after 429 Too Many Requests, which the server did not act on.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body, out any) (*Response, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	attempts := c.Attempts
	if attempts < 1 {
		attempts = 4
	}
	idempotent := method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	var lastErr error
	for attempt := 1; ; attempt++ {
		resp, retryAfter, err := c.once(ctx, method, u, payload, out)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		var r retryable
		if !errors.As(err, &r) || attempt >= attempts || (!r.rateLimited && !idempotent) || ctx.Err() != nil {
			if errors.As(err, &r) && r.rateLimited {
				return nil, fmt.Errorf("%w: %w", dnsprovider.ErrRateLimited, r.err)
			}
			if errors.As(err, &r) {
				return nil, r.err
			}
			return nil, err
		}
		wait := retryAfter
		if wait <= 0 {
			wait = time.Duration(1<<(attempt-1)) * time.Second
		}
		maxWait := c.MaxWait
		if maxWait <= 0 {
			maxWait = 30 * time.Second
		}
		wait = min(wait, maxWait)
		sleep := c.Sleep
		if sleep == nil {
			sleep = Sleep
		}
		if err := sleep(ctx, wait); err != nil {
			return nil, errors.Join(err, lastErr)
		}
	}
}

// retryable marks an error that another attempt may fix.
type retryable struct {
	err         error
	rateLimited bool
}

func (r retryable) Error() string { return r.err.Error() }
func (r retryable) Unwrap() error { return r.err }

func (c *Client) once(ctx context.Context, method, u string, payload []byte, out any) (*Response, time.Duration, error) {
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Auth != nil {
		c.Auth(req)
	}
	hc := c.HTTP
	if hc == nil {
		hc = defaultHTTP
	}
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		// url.Error contains the URL, which holds no credentials here
		// (they travel in headers or the body).
		return nil, 0, retryable{err: fmt.Errorf("%s: %w", c.Provider, err)}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return nil, 0, retryable{err: fmt.Errorf("%s: reading the answer: %w", c.Provider, err)}
	}
	if len(data) > MaxBody {
		return nil, 0, fmt.Errorf("%s: answer larger than %d bytes", c.Provider, MaxBody)
	}
	if resp.StatusCode >= 400 {
		var e error
		if c.DecodeError != nil {
			e = c.DecodeError(resp.StatusCode, data)
		}
		if e == nil {
			e = &dnsprovider.APIError{Provider: c.Provider, Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			return nil, retryAfter(resp.Header), retryable{err: e, rateLimited: true}
		case resp.StatusCode >= 500:
			return nil, retryAfter(resp.Header), retryable{err: e}
		}
		return nil, 0, e
	}
	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return nil, 0, fmt.Errorf("%s: unexpected answer: %w", c.Provider, err)
		}
	}
	return &Response{Status: resp.StatusCode, Header: resp.Header, Body: data}, 0, nil
}

func retryAfter(h http.Header) time.Duration {
	v := h.Get("Retry-After")
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}

// Sleep waits for d or until ctx is done.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// StatusErr returns the dnsprovider error an HTTP status stands for, if
// any: 401 and 403 ErrUnauthorized, 429 ErrRateLimited.
func StatusErr(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return dnsprovider.ErrUnauthorized
	case http.StatusTooManyRequests:
		return dnsprovider.ErrRateLimited
	}
	return nil
}
