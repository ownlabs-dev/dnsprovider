// Package providertest is the conformance suite every provider passes: it
// writes record sets of every supported type, reads them back, changes and
// deletes them, and checks that nothing else in the zone changed.
//
// It only touches names below one label it makes up for the run
// ("dnsprovider-test-1a2b3c"), and deletes them again at the end, so it
// can run against a real zone. Use a zone that is not in production
// anyway: a bug in a provider could still do damage.
package providertest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
)

// Options tune the suite to a provider.
type Options struct {
	// TTL for the sets the suite creates; at least the provider's minimum
	// (default one hour).
	TTL time.Duration
	// OtherTTL is the TTL the suite changes to (default two hours).
	OtherTTL time.Duration
	// Timeout for the whole suite (default 5 minutes).
	Timeout time.Duration
}

// Run runs the suite against p in zone.
func Run(t *testing.T, p dnsprovider.Provider, zone string, opts Options) {
	t.Helper()
	if opts.TTL == 0 {
		opts.TTL = time.Hour
	}
	if opts.OtherTTL == 0 {
		opts.OtherTTL = 2 * time.Hour
	}
	if opts.Timeout == 0 {
		opts.Timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), opts.Timeout)
	t.Cleanup(cancel)

	label := "dnsprovider-test-" + randomHex(3)
	under := func(name string) string { return name + "." + label }
	s := &suite{p: p, zone: zone, label: label, ctx: ctx}

	before := s.others(t)
	t.Cleanup(func() { s.cleanup(t) })

	ttl := opts.TTL
	longTXT := "v=DKIM1; k=rsa; p=" + strings.Repeat("MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA", 9)
	desired := []dnsprovider.RecordSet{
		{Name: under("a"), Type: "A", TTL: ttl, Values: []string{"192.0.2.1", "192.0.2.2"}},
		{Name: under("aaaa"), Type: "AAAA", TTL: ttl, Values: []string{"2001:db8::1"}},
		{Name: under("cname"), Type: "CNAME", TTL: ttl, Values: []string{"target.example.net."}},
		{Name: under("swap"), Type: "CNAME", TTL: ttl, Values: []string{"target.example.net."}},
		{Name: label, Type: "MX", TTL: ttl, Values: []string{"10 mx1.example.net.", "20 mx2.example.net."}},
		{Name: label, Type: "TXT", TTL: ttl, Values: []string{`"v=spf1 mx -all"`, `"hello world"`}},
		{Name: under("_domainkey"), Type: "TXT", TTL: ttl, Values: []string{dnsprovider.QuoteTXT(longTXT)}},
		{Name: under("_imaps._tcp"), Type: "SRV", TTL: ttl, Values: []string{"0 1 993 mail.example.net."}},
		{Name: label, Type: "CAA", TTL: ttl, Values: []string{`0 issue "letsencrypt.org"`}},
		{Name: under("_25._tcp.mail"), Type: "TLSA", TTL: ttl, Values: []string{"3 1 1 " + strings.Repeat("ab", 32)}},
		{Name: under("sub"), Type: "NS", TTL: ttl, Values: []string{"ns1.example.net.", "ns2.example.net."}},
	}

	t.Run("Zones", func(t *testing.T) {
		zones, err := p.Zones(ctx)
		if err != nil {
			t.Fatal(err)
		}
		z, _ := dnsprovider.Zone(zone)
		if !slices.Contains(zones, z) {
			t.Fatalf("Zones() = %v, does not contain %s", zones, z)
		}
	})

	t.Run("MissingZone", func(t *testing.T) {
		_, err := p.RecordSets(ctx, label+".invalid")
		if !errors.Is(err, dnsprovider.ErrZoneNotFound) {
			t.Fatalf("RecordSets of a missing zone: %v, want ErrZoneNotFound", err)
		}
	})

	if !t.Run("Create", func(t *testing.T) {
		changes := s.sync(t, desired)
		if len(changes) != len(desired) {
			t.Fatalf("planned %d changes, want %d creates", len(changes), len(desired))
		}
		for _, c := range changes {
			if c.Kind() != dnsprovider.Create {
				t.Errorf("planned %v, want a create", c)
			}
		}
		s.expect(t, desired)
	}) {
		return
	}

	t.Run("UpdateValues", func(t *testing.T) {
		upd := []dnsprovider.RecordSet{
			{Name: under("a"), Type: "A", Values: []string{"192.0.2.2", "192.0.2.3"}},
			{Name: label, Type: "MX", Values: []string{"5 mx3.example.net."}},
			{Name: label, Type: "TXT", Values: []string{`"v=spf1 -all"`}},
		}
		changes := s.sync(t, upd)
		if len(changes) != 3 {
			t.Fatalf("planned %v, want 3 updates", changes)
		}
		for i := range upd {
			upd[i].TTL = ttl // kept
		}
		s.expect(t, upd)
	})

	t.Run("UpdateTTL", func(t *testing.T) {
		upd := []dnsprovider.RecordSet{
			{Name: under("aaaa"), Type: "AAAA", TTL: opts.OtherTTL, Values: []string{"2001:db8::1"}},
		}
		if changes := s.sync(t, upd); len(changes) != 1 {
			t.Fatalf("planned %v, want 1 update", changes)
		}
		s.expect(t, upd)
	})

	t.Run("Delete", func(t *testing.T) {
		del := []dnsprovider.RecordSet{
			{Name: under("cname"), Type: "CNAME"},
			{Name: under("sub"), Type: "NS"},
		}
		if changes := s.sync(t, del); len(changes) != 2 {
			t.Fatalf("planned %v, want 2 deletes", changes)
		}
		cur := s.read(t)
		for _, d := range del {
			if _, ok := find(cur, d.Name, d.Type); ok {
				t.Errorf("%s %s still exists after the delete", d.Name, d.Type)
			}
		}
		if _, ok := find(cur, under("a"), "A"); !ok {
			t.Errorf("%s A is gone: the delete touched other sets", under("a"))
		}
	})

	// Replacing a CNAME by other records (and back) in one Apply: providers
	// that make changes one by one must delete before they create.
	t.Run("SwapCNAME", func(t *testing.T) {
		toA := []dnsprovider.RecordSet{
			{Name: under("swap"), Type: "CNAME"},
			{Name: under("swap"), Type: "A", TTL: ttl, Values: []string{"192.0.2.10"}},
		}
		if changes := s.sync(t, toA); len(changes) != 2 {
			t.Fatalf("planned %v, want a delete and a create", changes)
		}
		s.expect(t, toA[1:])
		back := []dnsprovider.RecordSet{
			{Name: under("swap"), Type: "A"},
			{Name: under("swap"), Type: "CNAME", TTL: ttl, Values: []string{"target.example.net."}},
		}
		s.sync(t, back)
		s.expect(t, back[1:])
	})

	t.Run("OthersUntouched", func(t *testing.T) {
		after := s.others(t)
		if !slices.EqualFunc(before, after, sameSet) {
			t.Fatalf("sets outside %s changed:\nbefore %v\nafter  %v", label, before, after)
		}
	})
}

type suite struct {
	p     dnsprovider.Provider
	zone  string
	label string
	ctx   context.Context
}

func (s *suite) read(t *testing.T) []dnsprovider.RecordSet {
	t.Helper()
	sets, err := s.p.RecordSets(s.ctx, s.zone)
	if err != nil {
		t.Fatalf("RecordSets: %v", err)
	}
	return sets
}

// sync plans and applies desired, then checks that planning again finds
// nothing left to do.
func (s *suite) sync(t *testing.T, desired []dnsprovider.RecordSet) []dnsprovider.Change {
	t.Helper()
	changes, err := dnsprovider.Plan(s.zone, s.read(t), desired)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if err := s.p.Apply(s.ctx, s.zone, changes); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	again, err := dnsprovider.Plan(s.zone, s.read(t), desired)
	if err != nil {
		t.Fatalf("Plan after Apply: %v", err)
	}
	if len(again) > 0 {
		t.Fatalf("after Apply, Plan still finds changes: %v", again)
	}
	return changes
}

// expect checks that the zone holds the sets (with their TTL, if set).
func (s *suite) expect(t *testing.T, want []dnsprovider.RecordSet) {
	t.Helper()
	cur := s.read(t)
	for _, w := range want {
		c, err := dnsprovider.Canonical(s.zone, w)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := find(cur, c.Name, c.Type)
		if !ok {
			t.Errorf("%s %s is missing", c.Name, c.Type)
			continue
		}
		if changes, _ := dnsprovider.Plan(s.zone, []dnsprovider.RecordSet{got}, []dnsprovider.RecordSet{c}); len(changes) > 0 {
			t.Errorf("%s %s reads back as %v, want %v", c.Name, c.Type, got, c)
		}
		if c.TTL != 0 && got.TTL != c.TTL {
			t.Errorf("%s %s has TTL %v, want %v", c.Name, c.Type, got.TTL, c.TTL)
		}
	}
}

// others returns the sets outside the suite's label.
func (s *suite) others(t *testing.T) []dnsprovider.RecordSet {
	t.Helper()
	var out []dnsprovider.RecordSet
	for _, rs := range s.read(t) {
		if !s.ours(rs.Name) {
			out = append(out, rs)
		}
	}
	return out
}

func (s *suite) ours(name string) bool {
	return name == s.label || strings.HasSuffix(name, "."+s.label)
}

func (s *suite) cleanup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sets, err := s.p.RecordSets(ctx, s.zone)
	if err != nil {
		t.Logf("cleanup: %v", err)
		return
	}
	var changes []dnsprovider.Change
	for _, rs := range sets {
		if s.ours(rs.Name) {
			rs := rs
			changes = append(changes, dnsprovider.Change{Old: &rs})
		}
	}
	if len(changes) == 0 {
		return
	}
	if err := s.p.Apply(ctx, s.zone, changes); err != nil {
		t.Errorf("cleanup: deleting the test sets below %s: %v", s.label, err)
	}
}

func find(sets []dnsprovider.RecordSet, name, typ string) (dnsprovider.RecordSet, bool) {
	for _, rs := range sets {
		if rs.Name == name && rs.Type == typ {
			return rs, true
		}
	}
	return dnsprovider.RecordSet{}, false
}

func sameSet(a, b dnsprovider.RecordSet) bool {
	return a.Name == b.Name && a.Type == b.Type && a.TTL == b.TTL && slices.Equal(a.Values, b.Values)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
