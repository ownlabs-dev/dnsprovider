package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/providertest"
)

func newProvider(t *testing.T, base, token string) *Provider {
	t.Helper()
	p, err := New(Config{Token: token, BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	p.c.Sleep = func(context.Context, time.Duration) error { return nil }
	return p
}

func TestConformance(t *testing.T) {
	f, srv := newFake(t, "example.com", "example.org")
	providertest.Run(t, newProvider(t, srv.URL, f.token), "example.com", providertest.Options{})
}

func TestKeepsProxiedRecords(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, f.token)
	ctx := context.Background()
	// The proxied www record stays; a second address is added next to it.
	_, err := dnsprovider.Sync(ctx, p, "example.com", []dnsprovider.RecordSet{
		{Name: "www", Type: "A", Values: []string{"198.51.100.7", "198.51.100.8"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var kept, added bool
	for _, r := range f.records["zone1"] {
		if r.Name == "www.example.com" && r.Content == "198.51.100.7" {
			kept = r.Proxied != nil && *r.Proxied && r.Comment == "web"
		}
		if r.Name == "www.example.com" && r.Content == "198.51.100.8" {
			added = r.Proxied != nil && !*r.Proxied && r.TTL == 1
		}
	}
	if !kept || !added {
		t.Fatalf("kept the proxied record: %v, added a DNS-only one: %v; records %+v", kept, added, f.records["zone1"])
	}
	if len(f.batches) != 1 || len(f.batches[0].Deletes) != 0 {
		t.Fatalf("batches %+v, want one without deletes", f.batches)
	}
}

func TestProxiedTTLIsNotPatched(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, f.token)
	_, err := dnsprovider.Sync(context.Background(), p, "example.com", []dnsprovider.RecordSet{
		{Name: "www", Type: "A", TTL: time.Hour, Values: []string{"198.51.100.7"}},
		{Name: "dup", Type: "TXT", Values: []string{`"ab"`, `"a" "b"`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range f.batches {
		if len(b.Patches) != 0 {
			t.Fatalf("patched a proxied record: %+v", b.Patches)
		}
		if len(b.Posts) != 1 {
			t.Fatalf("posted %+v, want the TXT value once", b.Posts)
		}
	}
}

func TestBatchesKeepSetsTogether(t *testing.T) {
	f, srv := newFake(t, "example.com")
	f.perPage = 1000
	p := newProvider(t, srv.URL, f.token)
	var desired []dnsprovider.RecordSet
	for i := range 30 {
		var vals []string
		for j := range 10 {
			vals = append(vals, fmt.Sprintf("10.%d.0.%d", i, j))
		}
		desired = append(desired, dnsprovider.RecordSet{Name: fmt.Sprintf("s%02d", i), Type: "A", Values: vals})
	}
	if _, err := dnsprovider.Sync(context.Background(), p, "example.com", desired); err != nil {
		t.Fatal(err)
	}
	if len(f.batches) != 2 || f.batches[0].size() != 200 || f.batches[1].size() != 100 {
		t.Fatalf("batches of %d sets", len(f.batches))
	}
}

func TestWireFormat(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, f.token)
	_, err := dnsprovider.Sync(context.Background(), p, "example.com", []dnsprovider.RecordSet{
		{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 mail.example.com."}},
		{Name: "_imaps._tcp", Type: "SRV", Values: []string{"0 1 993 mail.example.com."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var mx, srvRec *cfRecord
	for i, r := range f.records["zone1"] {
		switch r.Type {
		case "MX":
			mx = &f.records["zone1"][i]
		case "SRV":
			srvRec = &f.records["zone1"][i]
		}
	}
	if mx == nil || mx.Name != "example.com" || mx.Content != "mail.example.com" || *mx.Priority != 10 || mx.TTL != 3600 || mx.Proxied != nil {
		t.Fatalf("MX sent as %+v", mx)
	}
	if srvRec == nil || !strings.Contains(string(srvRec.Data), `"target":"mail.example.com"`) || srvRec.Name != "_imaps._tcp.example.com" {
		t.Fatalf("SRV sent as %+v (data %s)", srvRec, srvRec.Data)
	}
}

func TestBatchesAreSplit(t *testing.T) {
	f, srv := newFake(t, "example.com")
	f.perPage = 1000
	p := newProvider(t, srv.URL, f.token)
	var vals []string
	for i := range 450 {
		vals = append(vals, fmt.Sprintf("10.0.%d.%d", i/250, i%250))
	}
	if _, err := dnsprovider.Sync(context.Background(), p, "example.com", []dnsprovider.RecordSet{{Name: "many", Type: "A", Values: vals}}); err != nil {
		t.Fatal(err)
	}
	if len(f.batches) != 3 {
		t.Fatalf("%d batches, want 3 (200, 200, 50)", len(f.batches))
	}
}

func TestErrors(t *testing.T) {
	f, srv := newFake(t, "example.com")
	ctx := context.Background()
	_, err := newProvider(t, srv.URL, "wrong-token").Zones(ctx)
	if !errors.Is(err, dnsprovider.ErrUnauthorized) || strings.Contains(err.Error(), "wrong-token") {
		t.Fatalf("wrong token: %v", err)
	}
	p := newProvider(t, srv.URL, f.token)
	if _, err := p.RecordSets(ctx, "missing.com"); !errors.Is(err, dnsprovider.ErrZoneNotFound) {
		t.Fatalf("missing zone: %v", err)
	}
}

func TestConfigHidesToken(t *testing.T) {
	c := Config{Token: "very-secret"}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c)} {
		if strings.Contains(s, "very-secret") {
			t.Fatalf("Config prints the token: %s", s)
		}
	}
}
