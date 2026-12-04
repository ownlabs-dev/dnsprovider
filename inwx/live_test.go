//go:build live

package inwx

import (
	"os"
	"testing"

	"github.com/ownlabs-dev/dnsprovider/providertest"
)

// TestLive runs the conformance suite against the real API. It needs
// DNSPROVIDER_LIVE_INWX_USER, DNSPROVIDER_LIVE_INWX_PASSWORD and DNSPROVIDER_LIVE_INWX_ZONE (optional: DNSPROVIDER_LIVE_INWX_TOTP, and DNSPROVIDER_LIVE_INWX_ENDPOINT for the test system), and writes below one made-up name in that zone, deleting it
// again at the end:
//
//	go test -tags live -run Live ./inwx/
func TestLive(t *testing.T) {
	p, err := New(Config{Username: env(t, "DNSPROVIDER_LIVE_INWX_USER"), Password: env(t, "DNSPROVIDER_LIVE_INWX_PASSWORD"), TOTPSecret: os.Getenv("DNSPROVIDER_LIVE_INWX_TOTP"), Endpoint: os.Getenv("DNSPROVIDER_LIVE_INWX_ENDPOINT")})
	if err != nil {
		t.Fatal(err)
	}
	providertest.Run(t, p, env(t, "DNSPROVIDER_LIVE_INWX_ZONE"), providertest.Options{})
}

func env(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s is not set", name)
	}
	return v
}
