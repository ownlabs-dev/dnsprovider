package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
)

func client(url string, waits *[]time.Duration) *Client {
	return &Client{
		Provider: "test",
		BaseURL:  url,
		Auth:     func(r *http.Request) { r.Header.Set("Authorization", "Bearer tok") },
		Sleep: func(_ context.Context, d time.Duration) error {
			*waits = append(*waits, d)
			return nil
		},
	}
}

func TestRetries(t *testing.T) {
	for _, tc := range []struct {
		method   string
		status   int
		wantHits int32
		wantErr  error
	}{
		{http.MethodPost, http.StatusTooManyRequests, 4, dnsprovider.ErrRateLimited},
		{http.MethodPost, http.StatusInternalServerError, 1, nil},
		{http.MethodGet, http.StatusBadGateway, 4, nil},
		{http.MethodGet, http.StatusBadRequest, 1, nil},
	} {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(tc.status)
		}))
		var waits []time.Duration
		_, err := client(srv.URL, &waits).Do(context.Background(), tc.method, "/x", nil, nil, nil)
		srv.Close()
		if err == nil || hits.Load() != tc.wantHits {
			t.Errorf("%s %d: %d requests, err %v; want %d and an error", tc.method, tc.status, hits.Load(), err, tc.wantHits)
		}
		if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
			t.Errorf("%s %d: %v, want %v", tc.method, tc.status, err, tc.wantErr)
		}
		if tc.wantHits > 1 && (len(waits) != int(tc.wantHits)-1 || waits[0] != 2*time.Second) {
			t.Errorf("%s %d: waited %v, want Retry-After (2s) between attempts", tc.method, tc.status, waits)
		}
	}
}

func TestRetryThenSuccess(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	var waits []time.Duration
	var out struct{ OK bool }
	if _, err := client(srv.URL, &waits).Do(context.Background(), http.MethodPost, "/", nil, map[string]int{"a": 1}, &out); err != nil || !out.OK {
		t.Fatalf("%v %v", out, err)
	}
	if waits[0] != time.Second {
		t.Fatalf("without Retry-After waited %v, want 1s", waits[0])
	}
}

func TestLimitsTheAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := []byte(strings.Repeat("x", 1<<20))
		for range MaxBody>>20 + 1 {
			_, _ = w.Write(chunk)
		}
	}))
	defer srv.Close()
	var waits []time.Duration
	_, err := client(srv.URL, &waits).Do(context.Background(), http.MethodGet, "/", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("an oversized answer: %v", err)
	}
}

func TestErrorsHideCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	var waits []time.Duration
	_, err := client(srv.URL, &waits).Do(context.Background(), http.MethodGet, "/", nil, nil, nil)
	if err == nil || strings.Contains(err.Error(), "tok") {
		t.Fatalf("%v", err)
	}
}

func TestStopsWhenCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{Provider: "test", BaseURL: srv.URL, Sleep: func(ctx context.Context, d time.Duration) error {
		cancel()
		return ctx.Err()
	}}
	if _, err := c.Do(ctx, http.MethodGet, "/", nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}
