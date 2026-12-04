package inwx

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

func newProvider(t *testing.T, endpoint string, cfg Config) *Provider {
	t.Helper()
	cfg.Endpoint = endpoint
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p.now = func() time.Time { return fixedNow }
	p.sleep = func(context.Context, time.Duration) error { return nil }
	return p
}

func TestConformance(t *testing.T) {
	f, srv := newFake(t, "example.com", "example.org")
	p := newProvider(t, srv.URL, Config{Username: f.user, Password: f.pass})
	providertest.Run(t, p, "example.com", providertest.Options{})
	if len(f.sessions) != 0 {
		t.Errorf("%d sessions left open", len(f.sessions))
	}
}

func TestTwoFactor(t *testing.T) {
	f, srv := newFake(t, "example.com")
	f.secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	clock := fixedNow
	f.clock = func() time.Time { return clock }
	ctx := context.Background()
	if _, err := newProvider(t, srv.URL, Config{Username: f.user, Password: f.pass}).Zones(ctx); !errors.Is(err, dnsprovider.ErrUnauthorized) {
		t.Fatalf("without the secret: %v", err)
	}
	p := newProvider(t, srv.URL, Config{Username: f.user, Password: f.pass, TOTPSecret: strings.ToLower(f.secret)})
	p.now = func() time.Time { return clock }
	var waited time.Duration
	p.sleep = func(_ context.Context, d time.Duration) error {
		waited += d
		clock = clock.Add(d)
		return nil
	}
	// Sync signs in twice (read, then apply): INWX takes each code once,
	// so the second sign-in waits for the next code.
	_, err := dnsprovider.Sync(ctx, p, "example.com", []dnsprovider.RecordSet{{Name: "www", Type: "A", Values: []string{"192.0.2.1"}}})
	if err != nil {
		t.Fatalf("Sync with two-factor: %v", err)
	}
	if waited <= 0 || waited > 30*time.Second {
		t.Fatalf("waited %v for the next code, want up to 30s", waited)
	}
}

// TestTOTP uses the SHA-1 test vectors of RFC 6238, appendix B (the last
// six of their eight digits).
func TestTOTP(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // "12345678901234567890"
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		got, err := totp(secret, time.Unix(unix, 0))
		if err != nil || got != want {
			t.Errorf("totp at %d = %q, %v; want %q", unix, got, err, want)
		}
	}
	if _, err := totp("not base32!", time.Now()); err == nil {
		t.Error("an invalid secret is accepted")
	}
}

func TestWireFormat(t *testing.T) {
	f, srv := newFake(t, "example.com")
	p := newProvider(t, srv.URL, Config{Username: f.user, Password: f.pass})
	_, err := dnsprovider.Sync(context.Background(), p, "example.com", []dnsprovider.RecordSet{
		{Name: "@", Type: "MX", Values: []string{"10 mail.example.com."}},
		{Name: "@", Type: "TXT", Values: []string{dnsprovider.QuoteTXT(strings.Repeat("k", 300))}},
		{Name: "_imaps._tcp", Type: "SRV", Values: []string{"0 1 993 mail.example.com."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]fakeRecord{}
	for _, r := range f.domains["example.com"] {
		got[r.Type] = r
	}
	if mx := got["MX"]; mx.Name != "example.com" || mx.Content != "mail.example.com" || mx.Prio != 10 || mx.TTL != 3600 {
		t.Errorf("MX sent as %+v", mx)
	}
	if txt := got["TXT"]; txt.Content != strings.Repeat("k", 300) {
		t.Errorf("TXT sent as %q, want the text joined and unquoted", txt.Content)
	}
	if s := got["SRV"]; s.Name != "_imaps._tcp.example.com" || s.Content != "1 993 mail.example.com" || s.Prio != 0 {
		t.Errorf("SRV sent as %+v", s)
	}
}

func TestErrors(t *testing.T) {
	f, srv := newFake(t, "example.com")
	ctx := context.Background()
	_, err := newProvider(t, srv.URL, Config{Username: f.user, Password: "wrong-password"}).Zones(ctx)
	if !errors.Is(err, dnsprovider.ErrUnauthorized) || strings.Contains(err.Error(), "wrong-password") {
		t.Fatalf("wrong password: %v", err)
	}
	p := newProvider(t, srv.URL, Config{Username: f.user, Password: f.pass})
	if _, err := p.RecordSets(ctx, "missing.com"); !errors.Is(err, dnsprovider.ErrZoneNotFound) {
		t.Fatalf("missing zone: %v", err)
	}
}

func TestConfigHidesSecrets(t *testing.T) {
	c := Config{Username: "user", Password: "very-secret", TOTPSecret: "ALSOSECRET"}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c)} {
		if strings.Contains(s, "very-secret") || strings.Contains(s, "ALSOSECRET") {
			t.Fatalf("Config prints a secret: %s", s)
		}
	}
}
