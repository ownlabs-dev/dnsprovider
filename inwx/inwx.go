// Package inwx changes DNS records at INWX, through the DomRobot JSON-RPC
// API, with the account's user name and password, and the secret of its
// two-factor sign-in if it has one. A sub-account limited to the
// nameserver functions is enough.
//
// INWX keeps single records, not sets: the package groups them by name and
// type, and turns MX and SRV priorities into zone file values and back.
// Every call signs in, works and signs out again. Apply is not atomic: each
// record is its own request, and an error stops the rest. TTLs are 300
// seconds or more.
package inwx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/internal/httpx"
	"github.com/ownlabs-dev/dnsprovider/internal/rdata"
)

// DefaultEndpoint is the INWX API; TestEndpoint is INWX's test system
// (OT&E), which has its own accounts.
const (
	DefaultEndpoint = "https://api.domrobot.com/jsonrpc/"
	TestEndpoint    = "https://api.ote.domrobot.com/jsonrpc/"
)

// MinTTL is the smallest TTL INWX accepts.
const MinTTL = 300 * time.Second

// defaultTTL is used for sets created without a TTL (INWX's own default).
const defaultTTL = 3600

// Config holds what a Provider needs.
type Config struct {
	Username string
	Password string
	// TOTPSecret is the secret of the account's two-factor sign-in
	// (base32, as shown when it was set up), if it has one.
	TOTPSecret string
	// Endpoint replaces DefaultEndpoint, for example with TestEndpoint.
	Endpoint string
	// HTTPClient is used for the requests; its cookie jar is replaced per
	// session. Nil means a client with a 60 s timeout.
	HTTPClient *http.Client
}

// String hides the password and the secret, so a Config can be logged.
func (c Config) String() string {
	return fmt.Sprintf("inwx.Config{Username: %q, Password: %s, TOTPSecret: %s, Endpoint: %q}",
		c.Username, redact(c.Password), redact(c.TOTPSecret), c.Endpoint)
}

// GoString hides the secrets from %#v too.
func (c Config) GoString() string { return c.String() }

func redact(s string) string {
	if s == "" {
		return `""`
	}
	return "[redacted]"
}

// Provider changes records at INWX.
type Provider struct {
	cfg Config
	now func() time.Time

	// INWX accepts each two-factor code once: lastStep is the 30-second
	// step whose code was used last, and unlockMu makes sign-ins with a
	// code take turns.
	unlockMu sync.Mutex
	lastStep int64
	// sleep replaces the waits between retries (tests).
	sleep func(context.Context, time.Duration) error
}

var _ dnsprovider.Provider = (*Provider)(nil)

// New returns a Provider. It does not contact INWX: wrong credentials show
// in the first request, as dnsprovider.ErrUnauthorized.
func New(cfg Config) (*Provider, error) {
	if cfg.Username == "" || cfg.Password == "" {
		return nil, fmt.Errorf("inwx: user name and password are needed")
	}
	if cfg.TOTPSecret != "" {
		if _, err := totp(cfg.TOTPSecret, time.Now()); err != nil {
			return nil, fmt.Errorf("inwx: the two-factor secret is not valid base32")
		}
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = DefaultEndpoint
	}
	return &Provider{cfg: cfg, now: time.Now}, nil
}

// session is one signed-in connection.
type session struct {
	c *httpx.Client
}

type response struct {
	Code       int             `json:"code"`
	Msg        string          `json:"msg"`
	Reason     string          `json:"reason"`
	ReasonCode string          `json:"reasonCode"`
	ResData    json.RawMessage `json:"resData"`
}

// call sends one method. INWX answers HTTP 200 with its own code: 1000 to
// 1999 is success.
func (s *session) call(ctx context.Context, method string, params, out any) error {
	var resp response
	body := map[string]any{"method": method, "params": params}
	if _, err := s.c.Do(ctx, http.MethodPost, "", nil, body, &resp); err != nil {
		return err
	}
	if resp.Code < 1000 || resp.Code >= 2000 {
		return apiError(resp)
	}
	if out != nil && len(resp.ResData) > 0 {
		if err := json.Unmarshal(resp.ResData, out); err != nil {
			return fmt.Errorf("inwx: unexpected answer to %s: %w", method, err)
		}
	}
	return nil
}

func apiError(r response) error {
	msg := r.Msg
	if r.Reason != "" {
		msg += ": " + r.Reason
	}
	ae := &dnsprovider.APIError{Provider: "inwx", Code: strconv.Itoa(r.Code), Message: msg}
	switch r.Code {
	case 2200, 2201, 2202: // authentication error, authorization error, invalid authorization information
		ae.Err = dnsprovider.ErrUnauthorized
	case 2303: // object does not exist
		ae.Err = dnsprovider.ErrZoneNotFound
	case 2003, 2004, 2005, 2302, 2306, 2308: // missing or invalid parameter, object exists, policy error
		ae.Err = dnsprovider.ErrInvalidRecord
	case 2502: // session limit / rate limit exceeded
		ae.Err = dnsprovider.ErrRateLimited
	}
	return ae
}

// open signs in and returns the session; close it with logout.
func (p *Provider) open(ctx context.Context) (*session, error) {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Timeout: 60 * time.Second, Jar: jar}
	if p.cfg.HTTPClient != nil {
		c := *p.cfg.HTTPClient
		c.Jar = jar
		hc = &c
	}
	s := &session{c: &httpx.Client{Provider: "inwx", BaseURL: p.cfg.Endpoint, HTTP: hc, Sleep: p.sleep}}
	var login struct {
		TFA string `json:"tfa"`
	}
	if err := s.call(ctx, "account.login", map[string]any{"user": p.cfg.Username, "pass": p.cfg.Password}, &login); err != nil {
		return nil, err
	}
	if login.TFA != "" && login.TFA != "0" {
		if p.cfg.TOTPSecret == "" {
			s.logout()
			return nil, &dnsprovider.APIError{Provider: "inwx", Message: "the account needs a two-factor code: set TOTPSecret", Err: dnsprovider.ErrUnauthorized}
		}
		if err := p.unlock(ctx, s); err != nil {
			s.logout()
			return nil, err
		}
	}
	return s, nil
}

// unlock sends a two-factor code that was not used before, waiting for the
// next 30-second step if this provider already used the current one.
func (p *Provider) unlock(ctx context.Context, s *session) error {
	p.unlockMu.Lock()
	defer p.unlockMu.Unlock()
	now := p.now()
	if step := now.Unix() / 30; step <= p.lastStep {
		wait := time.Unix((p.lastStep+1)*30, 0).Sub(now)
		sleep := p.sleep
		if sleep == nil {
			sleep = httpx.Sleep
		}
		if err := sleep(ctx, wait); err != nil {
			return err
		}
		now = now.Add(wait)
	}
	code, err := totp(p.cfg.TOTPSecret, now)
	if err != nil {
		return err
	}
	p.lastStep = now.Unix() / 30
	return s.call(ctx, "account.unlock", map[string]any{"tan": code}, nil)
}

func (s *session) logout() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = s.call(ctx, "account.logout", nil, nil)
}

func (p *Provider) Zones(ctx context.Context) ([]string, error) {
	s, err := p.open(ctx)
	if err != nil {
		return nil, err
	}
	defer s.logout()
	var out []string
	for page := 1; ; page++ {
		var resp struct {
			Count   int `json:"count"`
			Domains []struct {
				Domain string `json:"domain"`
			} `json:"domains"`
		}
		if err := s.call(ctx, "nameserver.list", map[string]any{"page": page, "pagelimit": 100}, &resp); err != nil {
			return nil, err
		}
		for _, d := range resp.Domains {
			out = append(out, strings.ToLower(d.Domain))
		}
		if len(resp.Domains) == 0 || len(out) >= resp.Count {
			break
		}
	}
	slices.Sort(out)
	return out, nil
}

// id is a record ID, which INWX sends as a number or a string. It is sent
// back as a number when it is one, as the API documents.
type id string

func (i id) param() any {
	if n, err := strconv.ParseInt(string(i), 10, 64); err == nil {
		return n
	}
	return string(i)
}

func (i *id) UnmarshalJSON(b []byte) error {
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*i = id(n.String())
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	*i = id(s)
	return nil
}

type inwxRecord struct {
	ID      id     `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Content string `json:"content"`
	TTL     int64  `json:"ttl"`
	Prio    int    `json:"prio"`
}

func (s *session) records(ctx context.Context, z string) ([]inwxRecord, error) {
	var resp struct {
		Record []inwxRecord `json:"record"`
	}
	if err := s.call(ctx, "nameserver.info", map[string]any{"domain": z}, &resp); err != nil {
		return nil, err
	}
	return resp.Record, nil
}

func (p *Provider) RecordSets(ctx context.Context, zone string) ([]dnsprovider.RecordSet, error) {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return nil, err
	}
	s, err := p.open(ctx)
	if err != nil {
		return nil, err
	}
	defer s.logout()
	recs, err := s.records(ctx, z)
	if err != nil {
		return nil, err
	}
	sets := map[dnsprovider.Key]*dnsprovider.RecordSet{}
	for _, r := range recs {
		if r.Type == "SOA" {
			continue
		}
		name, ok := dnsprovider.Relative(r.Name, z)
		if !ok {
			continue
		}
		k := dnsprovider.Key{Name: name, Type: r.Type}
		ttl := time.Duration(r.TTL) * time.Second
		rs := sets[k]
		if rs == nil {
			rs = &dnsprovider.RecordSet{Name: name, Type: r.Type, TTL: ttl}
			sets[k] = rs
		}
		rs.TTL = min(rs.TTL, ttl)
		rs.Values = append(rs.Values, value(r))
	}
	out := make([]dnsprovider.RecordSet, 0, len(sets))
	for _, rs := range sets {
		if c, err := dnsprovider.Canonical(z, *rs); err == nil {
			out = append(out, c)
		} else {
			out = append(out, *rs)
		}
	}
	dnsprovider.SortRecordSets(out)
	return out, nil
}

// value turns a record into a zone file value.
func value(r inwxRecord) string {
	switch r.Type {
	case "CNAME", "NS", "PTR":
		return fqdn(r.Content)
	case "MX":
		return fmt.Sprintf("%d %s", r.Prio, fqdn(r.Content))
	case "SRV":
		// content is "weight port target", prio holds the priority.
		f := strings.Fields(r.Content)
		if len(f) == 3 {
			return fmt.Sprintf("%d %s %s %s", r.Prio, f[0], f[1], fqdn(f[2]))
		}
	case "TXT":
		if strings.HasPrefix(r.Content, `"`) {
			return r.Content
		}
		return rdata.QuoteTXT([]string{r.Content})
	}
	return r.Content
}

func fqdn(h string) string {
	if h == "" {
		return "."
	}
	if strings.HasSuffix(h, ".") {
		return h
	}
	return h + "."
}

// fields turns a canonical value into INWX's content and prio.
func fields(typ, v string) (content string, prio int, err error) {
	switch typ {
	case "CNAME", "NS", "PTR":
		return strings.TrimSuffix(v, "."), 0, nil
	case "MX":
		pref, host, err := rdata.MX(v)
		if host != "." {
			host = strings.TrimSuffix(host, ".")
		}
		return host, int(pref), err
	case "SRV":
		pr, w, port, target, err := rdata.SRV(v)
		if target != "." {
			target = strings.TrimSuffix(target, ".")
		}
		return fmt.Sprintf("%d %d %s", w, port, target), int(pr), err
	case "TXT":
		strs, err := rdata.Strings(v)
		return strings.Join(strs, ""), 0, err
	}
	return v, 0, nil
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
	for _, c := range changes {
		if n := c.New; n != nil && n.TTL != 0 && n.TTL < MinTTL {
			return fmt.Errorf("%w: %s %s: INWX needs a TTL of at least %v", dnsprovider.ErrInvalidRecord, n.Name, n.Type, MinTTL)
		}
	}
	s, err := p.open(ctx)
	if err != nil {
		return err
	}
	defer s.logout()
	recs, err := s.records(ctx, z)
	if err != nil {
		return err
	}
	existing := map[dnsprovider.Key]map[string][]inwxRecord{}
	for _, r := range recs {
		name, ok := dnsprovider.Relative(r.Name, z)
		if !ok {
			continue
		}
		k := dnsprovider.Key{Name: name, Type: r.Type}
		v := value(r)
		if c, err := rdata.Canonical(r.Type, v, z+"."); err == nil {
			v = c
		}
		if existing[k] == nil {
			existing[k] = map[string][]inwxRecord{}
		}
		ck := rdata.CompareKey(r.Type, v)
		existing[k][ck] = append(existing[k][ck], r)
	}
	for _, c := range dnsprovider.InOrder(changes) {
		if err := p.applyOne(ctx, s, z, c, existing[c.Key()]); err != nil {
			return fmt.Errorf("inwx: %s: %w", c, err)
		}
	}
	return nil
}

func (p *Provider) applyOne(ctx context.Context, s *session, z string, c dnsprovider.Change, have map[string][]inwxRecord) error {
	k := c.Key()
	keep := map[string]bool{}
	// Deletes first, so that a name never has a CNAME and another record
	// at once.
	if c.New != nil {
		for _, v := range c.New.Values {
			keep[rdata.CompareKey(k.Type, v)] = true
		}
	}
	keys := make([]string, 0, len(have))
	for ck := range have {
		keys = append(keys, ck)
	}
	slices.Sort(keys)
	for _, ck := range keys {
		rs := have[ck]
		if keep[ck] {
			rs = rs[1:]
		}
		for _, r := range rs {
			if err := s.call(ctx, "nameserver.deleteRecord", map[string]any{"id": r.ID.param()}, nil); err != nil {
				return err
			}
		}
	}
	if c.New == nil {
		return nil
	}
	name := k.Name
	if name == "@" {
		name = ""
	}
	ttl := int64(c.New.TTL / time.Second)
	for _, v := range c.New.Values {
		ck := rdata.CompareKey(k.Type, v)
		if rs, ok := have[ck]; ok {
			if ttl != 0 && rs[0].TTL != ttl {
				if err := s.call(ctx, "nameserver.updateRecord", map[string]any{"id": rs[0].ID.param(), "ttl": ttl}, nil); err != nil {
					return err
				}
			}
			continue
		}
		content, prio, err := fields(k.Type, v)
		if err != nil {
			return err
		}
		t := ttl
		if t == 0 {
			t = defaultTTL
		}
		params := map[string]any{"domain": z, "name": name, "type": k.Type, "content": content, "ttl": t}
		if k.Type == "MX" || k.Type == "SRV" {
			params["prio"] = prio
		}
		if err := s.call(ctx, "nameserver.createRecord", params, nil); err != nil {
			return err
		}
	}
	return nil
}
