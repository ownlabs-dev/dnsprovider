// Package desec changes DNS records at deSEC (desec.io), with an API token
// of the account.
//
// deSEC works with record sets and values in zone file format, like
// dnsprovider itself, and Apply is atomic: all changes go in one bulk
// request that deSEC carries out completely or not at all. TTLs must be at
// least the domain's minimum (usually 3600 seconds) and at most 86400;
// sets created without a TTL get the domain's minimum.
package desec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/internal/httpx"
)

// DefaultBaseURL is the deSEC API.
const DefaultBaseURL = "https://desec.io/api/v1"

// MaxTTL is the largest TTL deSEC accepts.
const MaxTTL = 86400 * time.Second

// defaultTTL is used when the domain does not say its minimum.
const defaultTTL = 3600

// Config holds what a Provider needs.
type Config struct {
	// Token is an API token of the deSEC account.
	Token string
	// BaseURL replaces DefaultBaseURL (for tests).
	BaseURL string
	// HTTPClient replaces the default client (60 s timeout).
	HTTPClient *http.Client
}

// String hides the token, so a Config can be logged.
func (c Config) String() string {
	t := `""`
	if c.Token != "" {
		t = "[redacted]"
	}
	return fmt.Sprintf("desec.Config{Token: %s, BaseURL: %q}", t, c.BaseURL)
}

// GoString hides the token from %#v too.
func (c Config) GoString() string { return c.String() }

// Provider changes records at deSEC.
type Provider struct {
	c *httpx.Client
}

var _ dnsprovider.Provider = (*Provider)(nil)

// New returns a Provider. It does not contact deSEC: a wrong token shows
// in the first request, as dnsprovider.ErrUnauthorized.
func New(cfg Config) (*Provider, error) {
	if cfg.Token == "" {
		return nil, fmt.Errorf("desec: an API token is needed")
	}
	base := cfg.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	token := cfg.Token
	return &Provider{c: &httpx.Client{
		Provider:    "desec",
		BaseURL:     base,
		HTTP:        cfg.HTTPClient,
		Auth:        func(r *http.Request) { r.Header.Set("Authorization", "Token "+token) },
		DecodeError: decodeError,
	}}, nil
}

func decodeError(status int, body []byte) error {
	ae := &dnsprovider.APIError{Provider: "desec", Status: status, Err: httpx.StatusErr(status)}
	ae.Message = messages(body)
	if ae.Err == nil && status == http.StatusBadRequest {
		ae.Err = dnsprovider.ErrInvalidRecord
	}
	return ae
}

// messages collects the texts of a deSEC error body: {"detail": "…"}, or
// for bulk requests a list with one object of field errors per set ({} for
// the sets without errors).
func messages(body []byte) string {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return strings.TrimSpace(string(body[:min(len(body), 200)]))
	}
	var out []string
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch x := v.(type) {
		case string:
			if prefix != "" {
				x = prefix + ": " + x
			}
			out = append(out, x)
		case []any:
			for i, e := range x {
				p := prefix
				if _, isObj := e.(map[string]any); isObj && len(x) > 1 {
					p = strings.TrimPrefix(fmt.Sprintf("%s[%d]", prefix, i), ": ")
				}
				walk(p, e)
			}
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				p := k
				if k == "detail" || k == "non_field_errors" {
					p = prefix
				} else if prefix != "" {
					p = prefix + " " + k
				}
				walk(p, x[k])
			}
		}
	}
	walk("", v)
	return strings.Join(out, "; ")
}

type domain struct {
	Name       string `json:"name"`
	MinimumTTL int64  `json:"minimum_ttl"`
}

func (p *Provider) Zones(ctx context.Context) ([]string, error) {
	var out []string
	err := p.pages(ctx, "/domains/", func(raw []byte) error {
		var ds []domain
		if err := json.Unmarshal(raw, &ds); err != nil {
			return err
		}
		for _, d := range ds {
			out = append(out, d.Name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(out)
	return out, nil
}

// pages reads a list, following the "next" links deSEC sends when a list
// is longer than one page (500 items).
func (p *Provider) pages(ctx context.Context, path string, each func([]byte) error) error {
	q := url.Values{"cursor": {""}}
	for range 10000 {
		resp, err := p.c.Do(ctx, http.MethodGet, path, q, nil, nil)
		if err != nil {
			return err
		}
		if err := each(resp.Body); err != nil {
			return fmt.Errorf("desec: unexpected answer: %w", err)
		}
		next := nextCursor(resp.Header)
		if next == "" {
			return nil
		}
		q = url.Values{"cursor": {next}}
	}
	return fmt.Errorf("desec: too many pages")
}

// nextCursor returns the cursor of the rel="next" link, if any.
func nextCursor(h http.Header) string {
	for _, link := range h.Values("Link") {
		for part := range strings.SplitSeq(link, ",") {
			target, params, ok := strings.Cut(part, ";")
			if !ok || !strings.Contains(params, `rel="next"`) {
				continue
			}
			u, err := url.Parse(strings.Trim(strings.TrimSpace(target), "<>"))
			if err != nil {
				continue
			}
			if c := u.Query().Get("cursor"); c != "" {
				return c
			}
		}
	}
	return ""
}

type rrset struct {
	Subname string   `json:"subname"`
	Type    string   `json:"type"`
	TTL     int64    `json:"ttl,omitempty"`
	Records []string `json:"records"`
}

func (p *Provider) RecordSets(ctx context.Context, zone string) ([]dnsprovider.RecordSet, error) {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return nil, err
	}
	var out []dnsprovider.RecordSet
	err = p.pages(ctx, domainPath(z)+"rrsets/", func(raw []byte) error {
		var sets []rrset
		if err := json.Unmarshal(raw, &sets); err != nil {
			return err
		}
		for _, s := range sets {
			if s.Type == "SOA" {
				continue
			}
			name := s.Subname
			if name == "" {
				name = "@"
			}
			rs := dnsprovider.RecordSet{Name: name, Type: s.Type, TTL: time.Duration(s.TTL) * time.Second, Values: s.Records}
			if c, err := dnsprovider.Canonical(z, rs); err == nil {
				rs = c
			}
			out = append(out, rs)
		}
		return nil
	})
	if err != nil {
		return nil, zoneErr(err, z)
	}
	dnsprovider.SortRecordSets(out)
	return out, nil
}

func (p *Provider) Apply(ctx context.Context, zone string, changes []dnsprovider.Change) error {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return err
	}
	if changes, err = dnsprovider.CheckChanges(z, changes); err != nil {
		return err
	}
	if len(changes) == 0 {
		return nil
	}
	minTTL := int64(0)
	body := make([]rrset, 0, len(changes))
	for _, c := range changes {
		k := c.Key()
		s := rrset{Subname: k.Name, Type: k.Type, Records: []string{}}
		if s.Subname == "@" {
			s.Subname = ""
		}
		if c.New != nil {
			if c.New.TTL > MaxTTL {
				return fmt.Errorf("%w: %s %s: deSEC takes TTLs up to %v", dnsprovider.ErrInvalidRecord, k.Name, k.Type, MaxTTL)
			}
			s.Records = c.New.Values
			s.TTL = int64(c.New.TTL / time.Second)
			if s.TTL == 0 && c.Kind() == dnsprovider.Create {
				// deSEC needs a TTL to create a set: the domain's minimum.
				if minTTL == 0 {
					if minTTL, err = p.minimumTTL(ctx, z); err != nil {
						return err
					}
				}
				s.TTL = minTTL
			}
		}
		body = append(body, s)
	}
	if _, err := p.c.Do(ctx, http.MethodPatch, domainPath(z)+"rrsets/", nil, body, nil); err != nil {
		return zoneErr(err, z)
	}
	return nil
}

func (p *Provider) minimumTTL(ctx context.Context, z string) (int64, error) {
	var d domain
	if _, err := p.c.Do(ctx, http.MethodGet, domainPath(z), nil, nil, &d); err != nil {
		return 0, zoneErr(err, z)
	}
	if d.MinimumTTL <= 0 {
		return defaultTTL, nil
	}
	return d.MinimumTTL, nil
}

func domainPath(z string) string { return "/domains/" + url.PathEscape(z) + "/" }

// zoneErr marks 404 on a domain's paths as ErrZoneNotFound: deSEC answers
// 404 for domains that do not exist or belong to someone else.
func zoneErr(err error, z string) error {
	if ae, ok := err.(*dnsprovider.APIError); ok && ae.Status == http.StatusNotFound && ae.Err == nil {
		ae.Err = dnsprovider.ErrZoneNotFound
		if ae.Message == "" || ae.Message == "Not found." {
			ae.Message = "zone " + z + " not found"
		}
	}
	return err
}
