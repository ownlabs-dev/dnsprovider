// Package hetzner changes DNS records at Hetzner, through the zones of the
// Hetzner Cloud API (api.hetzner.cloud/v1/zones), with an API token of a
// Cloud project (read and write).
//
// The API works with record sets and values in zone file format, like
// dnsprovider itself. Apply is not atomic: each change is its own request,
// made one after the other, and an error stops the rest. TTLs are 60
// seconds or more. Only zones in primary mode can be changed.
package hetzner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/internal/httpx"
)

// DefaultBaseURL is the Hetzner Cloud API.
const DefaultBaseURL = "https://api.hetzner.cloud/v1"

// MinTTL is the smallest TTL the API accepts.
const MinTTL = 60 * time.Second

// Config holds what a Provider needs.
type Config struct {
	// Token is an API token of the Cloud project that holds the zones.
	Token string
	// BaseURL replaces DefaultBaseURL (for tests).
	BaseURL string
	// HTTPClient replaces the default client (60 s timeout).
	HTTPClient *http.Client
	// PollInterval is the first wait while a change is still running
	// (default 500 ms, doubling up to 5 s).
	PollInterval time.Duration
}

// String hides the token, so a Config can be logged.
func (c Config) String() string {
	return fmt.Sprintf("hetzner.Config{Token: %s, BaseURL: %q}", redact(c.Token), c.BaseURL)
}

// GoString hides the token from %#v too.
func (c Config) GoString() string { return c.String() }

func redact(s string) string {
	if s == "" {
		return `""`
	}
	return "[redacted]"
}

// Provider changes records at Hetzner.
type Provider struct {
	c    *httpx.Client
	poll time.Duration
}

var _ dnsprovider.Provider = (*Provider)(nil)

// New returns a Provider. It does not contact Hetzner: a wrong token shows
// in the first request, as dnsprovider.ErrUnauthorized.
func New(cfg Config) (*Provider, error) {
	if cfg.Token == "" {
		return nil, fmt.Errorf("hetzner: an API token is needed")
	}
	base := cfg.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	token := cfg.Token
	poll := cfg.PollInterval
	if poll <= 0 {
		poll = 500 * time.Millisecond
	}
	return &Provider{
		c: &httpx.Client{
			Provider:    "hetzner",
			BaseURL:     base,
			HTTP:        cfg.HTTPClient,
			Auth:        func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) },
			DecodeError: decodeError,
		},
		poll: poll,
	}, nil
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeError(status int, body []byte) error {
	var e apiError
	_ = json.Unmarshal(body, &e)
	ae := &dnsprovider.APIError{Provider: "hetzner", Status: status, Code: e.Error.Code, Message: e.Error.Message}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden || e.Error.Code == "unauthorized" || e.Error.Code == "forbidden":
		ae.Err = dnsprovider.ErrUnauthorized
	case status == http.StatusTooManyRequests || e.Error.Code == "rate_limit_exceeded":
		ae.Err = dnsprovider.ErrRateLimited
	case e.Error.Code == "invalid_input" || e.Error.Code == "incorrect_zone_mode" || e.Error.Code == "uniqueness_error":
		ae.Err = dnsprovider.ErrInvalidRecord
	}
	return ae
}

type pagination struct {
	Meta struct {
		Pagination struct {
			NextPage *int `json:"next_page"`
		} `json:"pagination"`
	} `json:"meta"`
}

type zone struct {
	Name string `json:"name"`
	Mode string `json:"mode"`
}

func (p *Provider) Zones(ctx context.Context) ([]string, error) {
	var out []string
	for page := 1; ; {
		var resp struct {
			Zones []zone `json:"zones"`
			pagination
		}
		q := url.Values{"mode": {"primary"}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if _, err := p.c.Do(ctx, http.MethodGet, "/zones", q, nil, &resp); err != nil {
			return nil, err
		}
		for _, z := range resp.Zones {
			out = append(out, z.Name)
		}
		next := resp.Meta.Pagination.NextPage
		if next == nil || *next <= page {
			break
		}
		page = *next
	}
	slices.Sort(out)
	return out, nil
}

type rrset struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	TTL     *int64   `json:"ttl"`
	Records []record `json:"records"`
}

type record struct {
	Value   string `json:"value"`
	Comment string `json:"comment,omitempty"`
}

func (p *Provider) RecordSets(ctx context.Context, zone string) ([]dnsprovider.RecordSet, error) {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return nil, err
	}
	var out []dnsprovider.RecordSet
	for page := 1; ; {
		var resp struct {
			RRSets []rrset `json:"rrsets"`
			pagination
		}
		q := url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if _, err := p.c.Do(ctx, http.MethodGet, zonePath(z)+"/rrsets", q, nil, &resp); err != nil {
			return nil, zoneErr(err, z)
		}
		for _, s := range resp.RRSets {
			if s.Type == "SOA" {
				continue
			}
			rs := dnsprovider.RecordSet{Name: s.Name, Type: s.Type}
			if s.TTL != nil {
				rs.TTL = time.Duration(*s.TTL) * time.Second
			}
			for _, r := range s.Records {
				rs.Values = append(rs.Values, r.Value)
			}
			out = append(out, canonical(z, rs))
		}
		next := resp.Meta.Pagination.NextPage
		if next == nil || *next <= page {
			break
		}
		page = *next
	}
	dnsprovider.SortRecordSets(out)
	return out, nil
}

// canonical brings a set read from Hetzner into canonical form; values the
// package cannot parse stay as they are.
func canonical(zone string, rs dnsprovider.RecordSet) dnsprovider.RecordSet {
	if c, err := dnsprovider.Canonical(zone, rs); err == nil {
		return c
	}
	return rs
}

type action struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (p *Provider) Apply(ctx context.Context, zone string, changes []dnsprovider.Change) error {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return err
	}
	if changes, err = dnsprovider.CheckChanges(z, changes); err != nil {
		return err
	}
	for _, c := range changes {
		if c.New != nil && c.New.TTL != 0 && c.New.TTL < MinTTL {
			return fmt.Errorf("%w: %s %s: Hetzner needs a TTL of at least %v", dnsprovider.ErrInvalidRecord, c.New.Name, c.New.Type, MinTTL)
		}
	}
	for _, c := range dnsprovider.InOrder(changes) {
		if err := p.apply(ctx, z, c); err != nil {
			return fmt.Errorf("hetzner: %s: %w", c, err)
		}
	}
	return nil
}

func (p *Provider) apply(ctx context.Context, z string, c dnsprovider.Change) error {
	k := c.Key()
	setPath := zonePath(z) + "/rrsets/" + url.PathEscape(k.Name) + "/" + url.PathEscape(k.Type)
	var resp struct {
		Action *action `json:"action"`
	}
	switch c.Kind() {
	case dnsprovider.Create:
		body := rrset{Name: k.Name, Type: k.Type, TTL: ttlPtr(c.New.TTL), Records: records(c.New.Values)}
		if _, err := p.c.Do(ctx, http.MethodPost, zonePath(z)+"/rrsets", nil, body, &resp); err != nil {
			return zoneErr(err, z)
		}
		return p.wait(ctx, resp.Action)
	case dnsprovider.Update:
		if !slices.Equal(c.Old.Values, c.New.Values) {
			body := struct {
				Records []record `json:"records"`
			}{records(c.New.Values)}
			if _, err := p.c.Do(ctx, http.MethodPost, setPath+"/actions/set_records", nil, body, &resp); err != nil {
				return err
			}
			if err := p.wait(ctx, resp.Action); err != nil {
				return err
			}
		}
		if c.New.TTL != 0 && c.New.TTL != c.Old.TTL {
			resp.Action = nil
			body := struct {
				TTL *int64 `json:"ttl"`
			}{ttlPtr(c.New.TTL)}
			if _, err := p.c.Do(ctx, http.MethodPost, setPath+"/actions/change_ttl", nil, body, &resp); err != nil {
				return err
			}
			return p.wait(ctx, resp.Action)
		}
		return nil
	case dnsprovider.Delete:
		if _, err := p.c.Do(ctx, http.MethodDelete, setPath, nil, nil, &resp); err != nil {
			// A set that is already gone is deleted: this happens when a
			// DELETE is retried after a server error that came after the
			// deletion.
			if ae, ok := err.(*dnsprovider.APIError); ok && ae.Status == http.StatusNotFound && ae.Code == "not_found" {
				return nil
			}
			return err
		}
		return p.wait(ctx, resp.Action)
	}
	return nil
}

// wait polls an action until it is no longer running.
func (p *Provider) wait(ctx context.Context, a *action) error {
	interval := p.poll
	for a != nil && a.Status == "running" {
		if err := httpx.Sleep(ctx, interval); err != nil {
			return err
		}
		interval = min(interval*2, 5*time.Second)
		var resp struct {
			Action *action `json:"action"`
		}
		if _, err := p.c.Do(ctx, http.MethodGet, "/zones/actions/"+strconv.FormatInt(a.ID, 10), nil, nil, &resp); err != nil {
			return err
		}
		if resp.Action == nil {
			return fmt.Errorf("unexpected answer while waiting for action %d", a.ID)
		}
		a = resp.Action
	}
	if a != nil && a.Status == "error" {
		e := &dnsprovider.APIError{Provider: "hetzner", Message: "the change failed"}
		if a.Error != nil {
			e.Code, e.Message = a.Error.Code, a.Error.Message
		}
		return e
	}
	return nil
}

func records(values []string) []record {
	out := make([]record, len(values))
	for i, v := range values {
		out[i] = record{Value: v}
	}
	return out
}

func ttlPtr(d time.Duration) *int64 {
	if d == 0 {
		return nil
	}
	s := int64(d / time.Second)
	return &s
}

func zonePath(z string) string { return "/zones/" + url.PathEscape(z) }

// zoneErr turns "not found" on a request to the zone itself (listing or
// creating sets) into ErrZoneNotFound. On a set's own path it could also
// mean the set is missing, so those errors are left alone.
func zoneErr(err error, z string) error {
	if ae, ok := err.(*dnsprovider.APIError); ok && (ae.Status == http.StatusNotFound || ae.Code == "not_found") && ae.Err == nil {
		ae.Err = dnsprovider.ErrZoneNotFound
		if ae.Message == "" {
			ae.Message = "zone " + z + " not found"
		}
	}
	return err
}
