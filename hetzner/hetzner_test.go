package hetzner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/providertest"
)

func newProvider(t *testing.T, base, token string) *Provider {
	t.Helper()
	p, err := New(Config{Token: token, BaseURL: base, PollInterval: time.Millisecond})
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

func TestWireFormat(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, f.token)
	ctx := context.Background()
	_, err := dnsprovider.Sync(ctx, p, "example.com", []dnsprovider.RecordSet{
		{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 mail"}},
		{Name: "@", Type: "TXT", Values: []string{`"v=spf1 mx -all"`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mx := f.zones["example.com"]["@/MX"]
	if mx == nil || mx.Records[0].Value != "10 mail.example.com." || mx.TTL == nil || *mx.TTL != 3600 {
		t.Fatalf("MX stored as %+v", mx)
	}
	txt := f.zones["example.com"]["@/TXT"]
	if txt == nil || txt.Records[0].Value != `"v=spf1 mx -all"` || txt.TTL != nil {
		t.Fatalf("TXT stored as %+v (want the zone's default TTL: null)", txt)
	}
}

func TestReadsRelativeNames(t *testing.T) {
	f, srv := newFake(t, "example.com")
	f.zones["example.com"]["@/MX"] = &rrset{Name: "@", Type: "MX", TTL: i64(300), Records: []record{{Value: "10 mail"}}}
	sets, err := newProvider(t, srv.URL, f.token).RecordSets(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	for _, rs := range sets {
		if rs.Type == "MX" {
			if rs.Values[0] != "10 mail.example.com." || rs.TTL != 5*time.Minute {
				t.Fatalf("MX read as %v", rs)
			}
			return
		}
		if rs.Type == "SOA" {
			t.Fatal("SOA was returned")
		}
	}
	t.Fatal("MX missing")
}

func TestErrors(t *testing.T) {
	f, srv := newFake(t, "example.com")
	ctx := context.Background()

	_, err := newProvider(t, srv.URL, "wrong-token").Zones(ctx)
	if !errors.Is(err, dnsprovider.ErrUnauthorized) {
		t.Fatalf("wrong token: %v", err)
	}
	if strings.Contains(err.Error(), "wrong-token") {
		t.Fatalf("error contains the token: %v", err)
	}

	p := newProvider(t, srv.URL, f.token)
	if _, err := p.RecordSets(ctx, "missing.com"); !errors.Is(err, dnsprovider.ErrZoneNotFound) {
		t.Fatalf("missing zone: %v", err)
	}

	f.failNext = http.StatusTooManyRequests
	if _, err := dnsprovider.Sync(ctx, p, "example.com", []dnsprovider.RecordSet{{Name: "www", Type: "A", Values: []string{"192.0.2.1"}}}); err != nil {
		t.Fatalf("a rate-limited write is not retried: %v", err)
	}

	f.failNext = http.StatusInternalServerError
	_, err = dnsprovider.Sync(ctx, p, "example.com", []dnsprovider.RecordSet{{Name: "www2", Type: "A", Values: []string{"192.0.2.1"}}})
	if err == nil {
		t.Fatal("a failed create (POST) reports no error")
	}

	err = p.Apply(ctx, "example.com", []dnsprovider.Change{{New: &dnsprovider.RecordSet{Name: "x", Type: "A", TTL: 30 * time.Second, Values: []string{"192.0.2.1"}}}})
	if !errors.Is(err, dnsprovider.ErrInvalidRecord) {
		t.Fatalf("TTL below the minimum: %v", err)
	}
}

func TestConfigHidesToken(t *testing.T) {
	c := Config{Token: "very-secret"}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c)} {
		if strings.Contains(s, "very-secret") {
			t.Fatalf("Config prints the token: %s", s)
		}
	}
}
