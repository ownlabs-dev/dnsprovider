//go:build live

package desec

import (
	"os"
	"testing"
	"time"

	"github.com/ownlabs-dev/dnsprovider/providertest"
)

// TestLive runs the conformance suite against the real API. It needs
// DNSPROVIDER_LIVE_DESEC_TOKEN and DNSPROVIDER_LIVE_DESEC_ZONE, and writes below one made-up name in that zone, deleting it
// again at the end:
//
//	go test -tags live -run Live ./desec/
func TestLive(t *testing.T) {
	p, err := New(Config{Token: env(t, "DNSPROVIDER_LIVE_DESEC_TOKEN")})
	if err != nil {
		t.Fatal(err)
	}
	providertest.Run(t, p, env(t, "DNSPROVIDER_LIVE_DESEC_ZONE"), providertest.Options{TTL: time.Hour, OtherTTL: 2 * time.Hour})
}

func env(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s is not set", name)
	}
	return v
}
