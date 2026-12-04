package dnsprovider_test

import (
	"context"
	"fmt"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
	"github.com/ownlabs-dev/dnsprovider/memory"
)

// The records a mail server needs, planned first to show the changes,
// then applied. A real app uses hetzner.New, cloudflare.New, … instead of
// the memory provider.
func Example() {
	ctx := context.Background()
	p := memory.New("example.com")

	desired := []dnsprovider.RecordSet{
		{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 mail"}},
		{Name: "@", Type: "TXT", Values: []string{dnsprovider.QuoteTXT("v=spf1 mx -all")}},
		{Name: "_dmarc", Type: "TXT", Values: []string{`"v=DMARC1; p=quarantine"`}},
	}
	current, err := p.RecordSets(ctx, "example.com")
	if err != nil {
		panic(err)
	}
	changes, err := dnsprovider.Plan("example.com", current, desired)
	if err != nil {
		panic(err)
	}
	for _, c := range changes {
		fmt.Println(c)
	}
	if err := p.Apply(ctx, "example.com", changes); err != nil {
		panic(err)
	}

	// Once applied, there is nothing left to do.
	again, _ := dnsprovider.Sync(ctx, p, "example.com", desired)
	fmt.Println(len(again), "changes")
	// Output:
	// create @ MX (TTL 3600): 10 mail.example.com.
	// create @ TXT (default TTL): "v=spf1 mx -all"
	// create _dmarc TXT (default TTL): "v=DMARC1; p=quarantine"
	// 0 changes
}
