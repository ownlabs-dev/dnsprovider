// Package cloudflare changes DNS records at Cloudflare, with an API token
// that has the permissions Zone:Read and DNS:Edit for the zones.
//
// Cloudflare keeps single records, not sets: the package groups them by
// name and type, and turns MX priorities and the parts of SRV, CAA and
// TLSA records into zone file values and back. Apply sends all changes in
// one batch request, which Cloudflare carries out in one database
// transaction. Changes of more than 200 operations go in several batches,
// each set's operations in the same one (unless a single set needs more
// than 200).
//
// Records created through this package are "DNS only": not proxied. A
// record that stays the same keeps its proxy setting and comment. TTL 0
// is Cloudflare's "automatic". Proxied records always have the automatic
// TTL: give their sets TTL 0, or Plan keeps proposing a TTL change that
// Cloudflare does not make.
package cloudflare

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/internal/httpx"
	"github.com/ownlabs-dev/dnsprovider/internal/rdata"
)

// DefaultBaseURL is the Cloudflare API.
const DefaultBaseURL = "https://api.cloudflare.com/client/v4"

// MinTTL is the smallest TTL the API accepts (besides automatic).
const MinTTL = 60 * time.Second

// MaxTTL is the largest TTL the API accepts.
const MaxTTL = 86400 * time.Second

// batchSize is the most operations sent in one batch request.
const batchSize = 200

// Config holds what a Provider needs.
type Config struct {
	// Token is an API token with Zone:Read and DNS:Edit.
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
	return fmt.Sprintf("cloudflare.Config{Token: %s, BaseURL: %q}", t, c.BaseURL)
}

// GoString hides the token from %#v too.
func (c Config) GoString() string { return c.String() }

// Provider changes records at Cloudflare.
type Provider struct {
	c *httpx.Client

	mu  sync.Mutex
	ids map[string]string // zone name -> zone ID
}

var _ dnsprovider.Provider = (*Provider)(nil)

// New returns a Provider. It does not contact Cloudflare: a wrong token
// shows in the first request, as dnsprovider.ErrUnauthorized.
func New(cfg Config) (*Provider, error) {
	if cfg.Token == "" {
		return nil, fmt.Errorf("cloudflare: an API token is needed")
	}
	base := cfg.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	token := cfg.Token
	return &Provider{
		c: &httpx.Client{
			Provider:    "cloudflare",
			BaseURL:     base,
			HTTP:        cfg.HTTPClient,
			Auth:        func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) },
			DecodeError: decodeError,
		},
		ids: map[string]string{},
	}, nil
}

type apiMessage struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	Success    bool            `json:"success"`
	Errors     []apiMessage    `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo *struct {
		Page       int `json:"page"`
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
}

func decodeError(status int, body []byte) error {
	var e envelope
	_ = json.Unmarshal(body, &e)
	ae := &dnsprovider.APIError{Provider: "cloudflare", Status: status, Err: httpx.StatusErr(status)}
	var msgs, codes []string
	for _, m := range e.Errors {
		msgs = append(msgs, m.Message)
		codes = append(codes, strconv.Itoa(m.Code))
		// 10000: authentication error; 9109: invalid access token.
		if m.Code == 10000 || m.Code == 9109 {
			ae.Err = dnsprovider.ErrUnauthorized
		}
	}
	ae.Message = strings.Join(msgs, "; ")
	ae.Code = strings.Join(codes, ",")
	if ae.Err == nil && status == http.StatusBadRequest {
		ae.Err = dnsprovider.ErrInvalidRecord
	}
	return ae
}

// do sends a request and decodes the result of Cloudflare's envelope.
func (p *Provider) do(ctx context.Context, method, path string, q url.Values, body, result any) (*envelope, error) {
	var env envelope
	if _, err := p.c.Do(ctx, method, path, q, body, &env); err != nil {
		return nil, err
	}
	if !env.Success {
		b, _ := json.Marshal(env)
		return nil, decodeError(http.StatusOK, b)
	}
	if result != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, result); err != nil {
			return nil, fmt.Errorf("cloudflare: unexpected answer: %w", err)
		}
	}
	return &env, nil
}

type zoneInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (p *Provider) Zones(ctx context.Context) ([]string, error) {
	var out []string
	for page := 1; ; page++ {
		var zones []zoneInfo
		q := url.Values{"per_page": {"50"}, "page": {strconv.Itoa(page)}}
		env, err := p.do(ctx, http.MethodGet, "/zones", q, nil, &zones)
		if err != nil {
			return nil, err
		}
		p.mu.Lock()
		for _, z := range zones {
			out = append(out, z.Name)
			p.ids[z.Name] = z.ID
		}
		p.mu.Unlock()
		if env.ResultInfo == nil || page >= env.ResultInfo.TotalPages || len(zones) == 0 {
			break
		}
	}
	slices.Sort(out)
	return out, nil
}

func (p *Provider) zoneID(ctx context.Context, zone string) (string, error) {
	p.mu.Lock()
	id, ok := p.ids[zone]
	p.mu.Unlock()
	if ok {
		return id, nil
	}
	var zones []zoneInfo
	if _, err := p.do(ctx, http.MethodGet, "/zones", url.Values{"name": {zone}}, nil, &zones); err != nil {
		return "", err
	}
	for _, z := range zones {
		if z.Name == zone {
			p.mu.Lock()
			p.ids[zone] = z.ID
			p.mu.Unlock()
			return z.ID, nil
		}
	}
	return "", &dnsprovider.APIError{Provider: "cloudflare", Message: "zone " + zone + " not found", Err: dnsprovider.ErrZoneNotFound}
}

// cfRecord is a DNS record as the API returns and accepts it.
type cfRecord struct {
	ID       string          `json:"id,omitempty"`
	Name     string          `json:"name,omitempty"`
	Type     string          `json:"type,omitempty"`
	Content  string          `json:"content,omitempty"`
	TTL      int64           `json:"ttl,omitempty"`
	Priority *uint16         `json:"priority,omitempty"`
	Proxied  *bool           `json:"proxied,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
	Comment  string          `json:"comment,omitempty"`
}

type srvData struct {
	Priority uint16 `json:"priority"`
	Weight   uint16 `json:"weight"`
	Port     uint16 `json:"port"`
	Target   string `json:"target"`
}

type caaData struct {
	Flags uint8  `json:"flags"`
	Tag   string `json:"tag"`
	Value string `json:"value"`
}

type tlsaData struct {
	Usage        uint8  `json:"usage"`
	Selector     uint8  `json:"selector"`
	MatchingType uint8  `json:"matching_type"`
	Certificate  string `json:"certificate"`
}

func (p *Provider) records(ctx context.Context, id string) ([]cfRecord, error) {
	var out []cfRecord
	for page := 1; ; page++ {
		var recs []cfRecord
		q := url.Values{"per_page": {"5000"}, "page": {strconv.Itoa(page)}}
		env, err := p.do(ctx, http.MethodGet, "/zones/"+url.PathEscape(id)+"/dns_records", q, nil, &recs)
		if err != nil {
			return nil, err
		}
		out = append(out, recs...)
		if env.ResultInfo == nil || page >= env.ResultInfo.TotalPages || len(recs) == 0 {
			return out, nil
		}
	}
}

func (p *Provider) RecordSets(ctx context.Context, zone string) ([]dnsprovider.RecordSet, error) {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return nil, err
	}
	id, err := p.zoneID(ctx, z)
	if err != nil {
		return nil, err
	}
	recs, err := p.records(ctx, id)
	if err != nil {
		return nil, err
	}
	return group(z, recs), nil
}

// group turns records into canonical sets. A set whose records have
// different TTLs gets the smallest.
func group(z string, recs []cfRecord) []dnsprovider.RecordSet {
	sets := map[dnsprovider.Key]*dnsprovider.RecordSet{}
	var order []dnsprovider.Key
	for _, r := range recs {
		if r.Type == "SOA" {
			continue
		}
		name, ok := dnsprovider.Relative(r.Name, z)
		if !ok {
			continue
		}
		k := dnsprovider.Key{Name: name, Type: r.Type}
		rs, ok := sets[k]
		ttl := ttlOf(r.TTL)
		if !ok {
			rs = &dnsprovider.RecordSet{Name: name, Type: r.Type, TTL: ttl}
			sets[k] = rs
			order = append(order, k)
		} else if ttl < rs.TTL {
			rs.TTL = ttl
		}
		rs.Values = append(rs.Values, value(z, r))
	}
	out := make([]dnsprovider.RecordSet, 0, len(order))
	for _, k := range order {
		rs := *sets[k]
		if c, err := dnsprovider.Canonical(z, rs); err == nil {
			rs = c
		}
		out = append(out, rs)
	}
	dnsprovider.SortRecordSets(out)
	return out
}

func ttlOf(ttl int64) time.Duration {
	if ttl <= 1 {
		return 0 // automatic
	}
	return time.Duration(ttl) * time.Second
}

// value turns a record into a zone file value.
func value(z string, r cfRecord) string {
	switch r.Type {
	case "CNAME", "NS", "PTR":
		return fqdn(r.Content)
	case "MX":
		var pref uint16
		if r.Priority != nil {
			pref = *r.Priority
		}
		return fmt.Sprintf("%d %s", pref, fqdn(r.Content))
	case "TXT":
		if strings.HasPrefix(r.Content, `"`) {
			return r.Content
		}
		return rdata.QuoteTXT([]string{r.Content})
	case "SRV":
		var d srvData
		if json.Unmarshal(r.Data, &d) == nil && d.Target != "" {
			return fmt.Sprintf("%d %d %d %s", d.Priority, d.Weight, d.Port, fqdn(d.Target))
		}
	case "CAA":
		var d caaData
		if json.Unmarshal(r.Data, &d) == nil && d.Tag != "" {
			return fmt.Sprintf("%d %s %s", d.Flags, d.Tag, rdata.Quote(d.Value))
		}
	case "TLSA":
		var d tlsaData
		if json.Unmarshal(r.Data, &d) == nil && d.Certificate != "" {
			return fmt.Sprintf("%d %d %d %s", d.Usage, d.Selector, d.MatchingType, d.Certificate)
		}
	}
	return r.Content
}

// fqdn adds the trailing dot to a name Cloudflare returns without one.
func fqdn(name string) string {
	if name == "" || name == "." || strings.HasSuffix(name, ".") {
		if name == "" {
			return "."
		}
		return name
	}
	return name + "."
}

// toRecord turns a canonical value into the fields the API takes.
func toRecord(z, name, typ string, ttl time.Duration, v string) (cfRecord, error) {
	r := cfRecord{Name: strings.TrimSuffix(dnsprovider.Absolute(name, z), "."), Type: typ, TTL: 1}
	if ttl > 0 {
		r.TTL = int64(ttl / time.Second)
	}
	switch typ {
	case "A", "AAAA", "CNAME":
		f := false
		r.Proxied = &f
		r.Content = strings.TrimSuffix(v, ".")
	case "NS", "PTR":
		r.Content = strings.TrimSuffix(v, ".")
	case "TXT":
		r.Content = v
	case "MX":
		pref, host, err := rdata.MX(v)
		if err != nil {
			return r, err
		}
		r.Priority = &pref
		r.Content = trimDot(host)
	case "SRV":
		pr, w, port, target, err := rdata.SRV(v)
		if err != nil {
			return r, err
		}
		r.Data, _ = json.Marshal(srvData{Priority: pr, Weight: w, Port: port, Target: trimDot(target)})
	case "CAA":
		flags, tag, val, err := rdata.CAA(v)
		if err != nil {
			return r, err
		}
		r.Data, _ = json.Marshal(caaData{Flags: flags, Tag: tag, Value: val})
	case "TLSA":
		u, s, m, cert, err := rdata.TLSA(v)
		if err != nil {
			return r, err
		}
		r.Data, _ = json.Marshal(tlsaData{Usage: u, Selector: s, MatchingType: m, Certificate: cert})
	default:
		return r, fmt.Errorf("%w: %s", dnsprovider.ErrUnsupportedType, typ)
	}
	return r, nil
}

func trimDot(h string) string {
	if h == "." {
		return "."
	}
	return strings.TrimSuffix(h, ".")
}

type batch struct {
	Deletes []cfRecord `json:"deletes,omitempty"`
	Patches []cfRecord `json:"patches,omitempty"`
	Posts   []cfRecord `json:"posts,omitempty"`
}

func (b *batch) size() int { return len(b.Deletes) + len(b.Patches) + len(b.Posts) }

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
	for _, c := range changes {
		if n := c.New; n != nil && n.TTL != 0 && (n.TTL < MinTTL || n.TTL > MaxTTL) {
			return fmt.Errorf("%w: %s %s: Cloudflare takes TTLs from %v to %v", dnsprovider.ErrInvalidRecord, n.Name, n.Type, MinTTL, MaxTTL)
		}
	}
	id, err := p.zoneID(ctx, z)
	if err != nil {
		return err
	}
	recs, err := p.records(ctx, id)
	if err != nil {
		return err
	}
	// The records of each set, by canonical value (more than one if a
	// value is there twice, as Cloudflare allows for some types).
	existing := map[dnsprovider.Key]map[string][]cfRecord{}
	for _, r := range recs {
		name, ok := dnsprovider.Relative(r.Name, z)
		if !ok {
			continue
		}
		k := dnsprovider.Key{Name: name, Type: r.Type}
		v := value(z, r)
		if c, err := rdata.Canonical(r.Type, v, z+"."); err == nil {
			v = c
		}
		if existing[k] == nil {
			existing[k] = map[string][]cfRecord{}
		}
		ck := rdata.CompareKey(r.Type, v)
		existing[k][ck] = append(existing[k][ck], r)
	}

	// The operations of each set stay together, so that a set is never
	// half replaced when a large change needs several requests.
	var groups []batch
	for _, c := range changes {
		k := c.Key()
		have := existing[k]
		keep := map[string]bool{}
		var g batch
		if c.New != nil {
			for _, v := range c.New.Values {
				ck := rdata.CompareKey(k.Type, v)
				if keep[ck] {
					continue // the same value, split differently
				}
				keep[ck] = true
				if rs, ok := have[ck]; ok {
					r := rs[0]
					// Proxied records always have Cloudflare's automatic
					// TTL; patching it is refused.
					proxied := r.Proxied != nil && *r.Proxied
					if c.New.TTL != 0 && ttlOf(r.TTL) != c.New.TTL && !proxied {
						g.Patches = append(g.Patches, cfRecord{ID: r.ID, TTL: int64(c.New.TTL / time.Second)})
					}
					continue
				}
				r, err := toRecord(z, k.Name, k.Type, c.New.TTL, v)
				if err != nil {
					return fmt.Errorf("cloudflare: %s %s: %w", k.Name, k.Type, err)
				}
				g.Posts = append(g.Posts, r)
			}
		}
		cks := make([]string, 0, len(have))
		for ck := range have {
			cks = append(cks, ck)
		}
		slices.Sort(cks)
		for _, ck := range cks {
			rs := have[ck]
			if keep[ck] {
				rs = rs[1:] // duplicates of a kept value
			}
			for _, r := range rs {
				g.Deletes = append(g.Deletes, cfRecord{ID: r.ID})
			}
		}
		if g.size() > 0 {
			groups = append(groups, g)
		}
	}
	return p.send(ctx, id, groups)
}

// send packs the sets' operations into batches of at most batchSize
// operations without splitting a set, and sends them. Each batch is one
// transaction at Cloudflare. A set with more than batchSize operations
// goes alone, split, and is the only case where one set's change is not
// all or nothing.
func (p *Provider) send(ctx context.Context, id string, groups []batch) error {
	var cur batch
	flush := func() error {
		if cur.size() == 0 {
			return nil
		}
		_, err := p.do(ctx, http.MethodPost, "/zones/"+url.PathEscape(id)+"/dns_records/batch", nil, cur, nil)
		cur = batch{}
		return err
	}
	for _, g := range groups {
		if cur.size()+g.size() > batchSize {
			if err := flush(); err != nil {
				return err
			}
		}
		for g.size() > batchSize {
			var part batch
			n := batchSize
			take := func(from, to *[]cfRecord) {
				k := min(n, len(*from))
				*to = append(*to, (*from)[:k]...)
				*from = (*from)[k:]
				n -= k
			}
			take(&g.Deletes, &part.Deletes)
			take(&g.Patches, &part.Patches)
			take(&g.Posts, &part.Posts)
			cur = part
			if err := flush(); err != nil {
				return err
			}
		}
		cur.Deletes = append(cur.Deletes, g.Deletes...)
		cur.Patches = append(cur.Patches, g.Patches...)
		cur.Posts = append(cur.Posts, g.Posts...)
	}
	return flush()
}
