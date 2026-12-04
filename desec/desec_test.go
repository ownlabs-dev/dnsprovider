package desec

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
	f, srv := newFake(t, "example.com", "example.org", "example.net")
	providertest.Run(t, newProvider(t, srv.URL, f.token), "example.com", providertest.Options{TTL: time.Hour, OtherTTL: 2 * time.Hour})
}

func TestApplyIsOneRequest(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, f.token)
	changes, err := dnsprovider.Sync(context.Background(), p, "example.com", []dnsprovider.RecordSet{
		{Name: "@", Type: "MX", Values: []string{"10 mail"}},
		{Name: "www", Type: "A", Values: []string{"192.0.2.1"}},
		{Name: "@", Type: "TXT", Values: []string{`"v=spf1 mx -all"`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 3 || f.patches != 1 {
		t.Fatalf("%d changes in %d requests, want 3 in 1", len(changes), f.patches)
	}
	if got := f.domains["example.com"]["/MX"]; got.TTL != 3600 || got.Records[0] != "10 mail.example.com." {
		t.Fatalf("MX stored as %+v, want the domain's minimum TTL and an absolute name", got)
	}
}

func TestErrorsAreReadable(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, f.token)
	ctx := context.Background()
	_, err := dnsprovider.Sync(ctx, p, "example.com", []dnsprovider.RecordSet{
		{Name: "www", Type: "A", TTL: time.Minute, Values: []string{"192.0.2.1"}},
	})
	if !errors.Is(err, dnsprovider.ErrInvalidRecord) || !strings.Contains(err.Error(), "ttl: Ensure this value is greater than or equal to 3600.") {
		t.Fatalf("TTL below the minimum: %v", err)
	}
	if _, err := newProvider(t, srv.URL, "wrong-token").Zones(ctx); !errors.Is(err, dnsprovider.ErrUnauthorized) || strings.Contains(err.Error(), "wrong-token") {
		t.Fatalf("wrong token: %v", err)
	}
	if _, err := p.RecordSets(ctx, "missing.com"); !errors.Is(err, dnsprovider.ErrZoneNotFound) {
		t.Fatalf("missing zone: %v", err)
	}
}

func TestMessages(t *testing.T) {
	for body, want := range map[string]string{
		`{"detail": "Invalid token."}`:                        "Invalid token.",
		`[{}, {"ttl": ["Too small."]}]`:                       "[1] ttl: Too small.",
		`[{"non_field_errors": ["Duplicate."]}]`:              "Duplicate.",
		`{"records": ["Bad value."], "detail": "Something."}`: "Something.; records: Bad value.",
	} {
		if got := messages([]byte(body)); got != want {
			t.Errorf("messages(%s) = %q, want %q", body, got, want)
		}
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
