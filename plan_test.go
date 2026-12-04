package dnsprovider_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
)

type rs = dnsprovider.RecordSet

func TestPlanTouchesOnlyDesiredSets(t *testing.T) {
	current := []rs{
		{Name: "@", Type: "A", TTL: time.Hour, Values: []string{"192.0.2.1"}},
		{Name: "www", Type: "CNAME", TTL: time.Hour, Values: []string{"example.com."}},
		{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 old.example.net."}},
		{Name: "old", Type: "TXT", TTL: time.Hour, Values: []string{`"x"`}},
	}
	desired := []rs{
		{Name: "@", Type: "MX", Values: []string{"10 mail"}},                     // update, keeps TTL
		{Name: "mail", Type: "A", TTL: time.Hour, Values: []string{"192.0.2.9"}}, // create
		{Name: "old", Type: "TXT"},                                               // delete
		{Name: "@", Type: "A", Values: []string{"192.0.2.1"}},                    // same
	}
	changes, err := dnsprovider.Plan("example.com", current, desired)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range changes {
		got = append(got, c.Kind().String()+" "+c.Key().Name+" "+c.Key().Type)
	}
	want := "update @ MX, create mail A, delete old TXT"
	if strings.Join(got, ", ") != want {
		t.Fatalf("changes: %s\nwant:    %s", strings.Join(got, ", "), want)
	}
	if mx := changes[0].New; mx.TTL != time.Hour || mx.Values[0] != "10 mail.example.com." {
		t.Fatalf("MX update: %v", mx)
	}
}

func TestPlanComparesByMeaning(t *testing.T) {
	long := strings.Repeat("k", 400)
	current := []rs{
		{Name: "dkim._domainkey", Type: "TXT", TTL: time.Hour, Values: []string{`"` + long[:100] + `" "` + long[100:] + `"`}},
		{Name: "@", Type: "AAAA", TTL: time.Hour, Values: []string{"2001:0db8::0001"}},
		{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"20 b.example.net.", "10 a.example.net."}},
		{Name: "@", Type: "CAA", TTL: time.Hour, Values: []string{`0 issue "letsencrypt.org"`}},
	}
	desired := []rs{
		{Name: "dkim._domainkey", Type: "TXT", Values: []string{dnsprovider.QuoteTXT(long)}},
		{Name: "@", Type: "AAAA", Values: []string{"2001:db8::1"}},
		{Name: "", Type: "mx", Values: []string{"10 A.example.net.", "20 b.example.net.", "10 a.example.net."}},
		{Name: "example.com.", Type: "CAA", TTL: time.Hour, Values: []string{"0 issue letsencrypt.org"}},
	}
	changes, err := dnsprovider.Plan("Example.COM.", current, desired)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("equal sets planned as changes: %v", changes)
	}
}

func TestPlanTTL(t *testing.T) {
	current := []rs{{Name: "@", Type: "A", TTL: time.Hour, Values: []string{"192.0.2.1"}}}
	changes, err := dnsprovider.Plan("example.com", current, []rs{{Name: "@", Type: "A", TTL: 5 * time.Minute, Values: []string{"192.0.2.1"}}})
	if err != nil || len(changes) != 1 || changes[0].New.TTL != 5*time.Minute {
		t.Fatalf("TTL change: %v, %v", changes, err)
	}
}

func TestPlanRefuses(t *testing.T) {
	current := []rs{{Name: "www", Type: "A", TTL: time.Hour, Values: []string{"192.0.2.1"}}}
	for name, desired := range map[string][]rs{
		"twice":           {{Name: "a", Type: "A", Values: []string{"192.0.2.1"}}, {Name: "A", Type: "a", Values: []string{"192.0.2.2"}}},
		"cname next to A": {{Name: "www", Type: "CNAME", Values: []string{"example.net."}}},
		"cname at apex":   {{Name: "@", Type: "CNAME", Values: []string{"example.net."}}},
		"two cnames":      {{Name: "x", Type: "CNAME", Values: []string{"a.example.net.", "b.example.net."}}},
		"bad value":       {{Name: "x", Type: "A", Values: []string{"not-an-ip"}}},
		"bad name":        {{Name: "bad name", Type: "A", Values: []string{"192.0.2.1"}}},
		"other zone":      {{Name: "www.example.org.", Type: "A", Values: []string{"192.0.2.1"}}},
		"fraction TTL":    {{Name: "x", Type: "A", TTL: 1500 * time.Millisecond, Values: []string{"192.0.2.1"}}},
	} {
		if _, err := dnsprovider.Plan("example.com", current, desired); !errors.Is(err, dnsprovider.ErrInvalidRecord) {
			t.Errorf("%s: %v, want ErrInvalidRecord", name, err)
		}
	}
	_, err := dnsprovider.Plan("example.com", nil, []rs{{Name: "x", Type: "HTTPS", Values: []string{"1 . alpn=h2"}}})
	if !errors.Is(err, dnsprovider.ErrUnsupportedType) {
		t.Errorf("unsupported type: %v", err)
	}
	// Replacing the A record by a CNAME in one go is fine.
	_, err = dnsprovider.Plan("example.com", current, []rs{{Name: "www", Type: "A"}, {Name: "www", Type: "CNAME", Values: []string{"example.net."}}})
	if err != nil {
		t.Errorf("A replaced by CNAME: %v", err)
	}
}

func TestPlanKeepsUnparsedSets(t *testing.T) {
	current := []rs{{Name: "@", Type: "HTTPS", TTL: time.Hour, Values: []string{"1  .  alpn=h2"}}}
	changes, err := dnsprovider.Plan("example.com", current, []rs{{Name: "@", Type: "A", Values: []string{"192.0.2.1"}}})
	if err != nil || len(changes) != 1 {
		t.Fatalf("%v, %v", changes, err)
	}
}

func TestCheckChanges(t *testing.T) {
	a := &rs{Name: "a", Type: "A", Values: []string{"192.0.2.1"}}
	b := &rs{Name: "b", Type: "A", Values: []string{"192.0.2.1"}}
	empty := &rs{Name: "a", Type: "A"}
	for name, changes := range map[string][]dnsprovider.Change{
		"nothing": {{}},
		"rename":  {{Old: a, New: b}},
		"twice":   {{New: a}, {Old: a}},
		"empty":   {{New: empty}},
	} {
		if _, err := dnsprovider.CheckChanges("example.com", changes); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNames(t *testing.T) {
	if got := dnsprovider.Absolute("@", "Example.com."); got != "example.com." {
		t.Errorf("Absolute(@) = %q", got)
	}
	if got := dnsprovider.Absolute("WWW", "example.com"); got != "www.example.com." {
		t.Errorf("Absolute(www) = %q", got)
	}
	for fqdn, want := range map[string]string{"example.com.": "@", "a.b.Example.com": "a.b", "example.org.": "", "notexample.com": ""} {
		got, ok := dnsprovider.Relative(fqdn, "example.com")
		if got != want || ok != (want != "") {
			t.Errorf("Relative(%q) = %q, %v", fqdn, got, ok)
		}
	}
	for _, z := range []string{"", "a..b", "exa mple.com", "*.example.com", "bücher.de"} {
		if _, err := dnsprovider.Zone(z); err == nil {
			t.Errorf("Zone(%q) accepted", z)
		}
	}
}

func TestChangeString(t *testing.T) {
	old := &rs{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 a.example.net."}}
	c := dnsprovider.Change{Old: old, New: &rs{Name: "@", Type: "MX", Values: []string{"10 b.example.net."}}}
	if got := c.String(); got != "update @ MX (default TTL): 10 b.example.net., was: @ MX (TTL 3600): 10 a.example.net." {
		t.Errorf("String() = %q", got)
	}
}
