package memory_test

import (
	"testing"

	"github.com/ownlabs-dev/dnsprovider/memory"
	"github.com/ownlabs-dev/dnsprovider/providertest"
)

func TestConformance(t *testing.T) {
	p := memory.New("example.com")
	providertest.Run(t, p, "example.com", providertest.Options{})
}
