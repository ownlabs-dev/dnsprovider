// Package dnsprovider reads and changes DNS records at the provider that
// hosts a zone (Hetzner, Cloudflare, deSEC, INWX, …), behind one small
// interface.
//
// Records are handled as record sets: all records of one name and type,
// with their values in zone file (presentation) format, the same way for
// every provider:
//
//	dnsprovider.RecordSet{Name: "@", Type: "MX", TTL: time.Hour,
//		Values: []string{"10 mail.example.com."}}
//
// An app describes the record sets it needs, Plan compares them with what
// the zone holds and returns the changes (to show them before anything
// happens), and Apply makes them. Plan only ever touches the record sets it
// is given: everything else in the zone stays as it is.
//
//	p, _ := hetzner.New(hetzner.Config{Token: token})
//	current, _ := p.RecordSets(ctx, "example.com")
//	changes, _ := dnsprovider.Plan("example.com", current, desired)
//	// show changes, then:
//	err := p.Apply(ctx, "example.com", changes)
package dnsprovider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Provider reads and changes the records of the zones one set of
// credentials can manage. Zone names are lower case and without a trailing
// dot ("example.com"). Implementations are safe for concurrent use.
type Provider interface {
	// Zones lists the zones the credentials can change, sorted.
	Zones(ctx context.Context) ([]string, error)

	// RecordSets returns every record set of the zone, sorted by name and
	// type, with canonical names and values (see Canonical). SOA records
	// are left out: providers manage them. Types this package does not
	// parse are returned with their values as the provider gave them.
	// A zone the credentials cannot see is ErrZoneNotFound.
	RecordSets(ctx context.Context, zone string) ([]RecordSet, error)

	// Apply makes the changes, usually the result of Plan. Whether they
	// happen all at once depends on the provider (see its package docs);
	// after an error, read the zone and plan again to see what is left.
	Apply(ctx context.Context, zone string, changes []Change) error
}

// RecordSet is all records of one name and type in a zone.
type RecordSet struct {
	// Name relative to the zone, lower case, without a trailing dot: "@"
	// for the zone itself, "www", "_dmarc", "*.dev".
	Name string

	// Type in upper case: "A", "MX", "TXT", …
	Type string

	// TTL in whole seconds. Zero means the provider's default when
	// creating, and "leave as it is" in Plan.
	TTL time.Duration

	// Values in zone file format, one per record: "192.0.2.1",
	// "10 mail.example.com.", `"v=spf1 mx -all"`. Names in values are
	// absolute (with a trailing dot) in canonical form; Canonical also
	// accepts names relative to the zone, as in a zone file.
	Values []string
}

func (rs RecordSet) String() string {
	ttl := "default TTL"
	if rs.TTL > 0 {
		ttl = fmt.Sprintf("TTL %d", int64(rs.TTL/time.Second))
	}
	return fmt.Sprintf("%s %s (%s): %s", rs.Name, rs.Type, ttl, strings.Join(rs.Values, ", "))
}

// Key identifies a record set within a zone.
type Key struct {
	Name, Type string
}

func (rs RecordSet) Key() Key { return Key{rs.Name, rs.Type} }

// Change replaces one record set. Old is nil when the set is created, New
// is nil when it is deleted.
type Change struct {
	Old, New *RecordSet
}

// ChangeKind says what a Change does.
type ChangeKind int

const (
	Create ChangeKind = iota + 1
	Update
	Delete
)

func (k ChangeKind) String() string {
	switch k {
	case Create:
		return "create"
	case Update:
		return "update"
	case Delete:
		return "delete"
	}
	return "invalid"
}

// Kind says whether the change creates, updates or deletes the set. A
// change without Old and New is invalid (0).
func (c Change) Kind() ChangeKind {
	switch {
	case c.Old == nil && c.New != nil:
		return Create
	case c.Old != nil && c.New != nil:
		return Update
	case c.Old != nil && c.New == nil:
		return Delete
	}
	return 0
}

// Key is the name and type of the set the change is about.
func (c Change) Key() Key {
	if c.New != nil {
		return c.New.Key()
	}
	if c.Old != nil {
		return c.Old.Key()
	}
	return Key{}
}

func (c Change) String() string {
	switch c.Kind() {
	case Create:
		return "create " + c.New.String()
	case Update:
		return fmt.Sprintf("update %s, was: %s", c.New.String(), c.Old.String())
	case Delete:
		return "delete " + c.Old.String()
	}
	return "invalid change"
}

// Errors returned by providers, to be checked with errors.Is. Provider
// errors are *APIError values that wrap one of these where it applies.
var (
	// ErrZoneNotFound: the zone does not exist at the provider, or the
	// credentials cannot see it.
	ErrZoneNotFound = errors.New("dnsprovider: zone not found")
	// ErrUnauthorized: the credentials are wrong, expired or lack the
	// rights for the request.
	ErrUnauthorized = errors.New("dnsprovider: not authorized")
	// ErrInvalidRecord: a name, type, TTL or value is not valid, here or
	// at the provider.
	ErrInvalidRecord = errors.New("dnsprovider: invalid record")
	// ErrUnsupportedType: the record type cannot be written through this
	// package (or this provider).
	ErrUnsupportedType = errors.New("dnsprovider: unsupported record type")
	// ErrRateLimited: the provider kept refusing requests for too many
	// requests after the retries.
	ErrRateLimited = errors.New("dnsprovider: rate limited")
)

// APIError is an error answer from a provider. It never contains
// credentials.
type APIError struct {
	Provider string // "hetzner", "cloudflare", …
	Status   int    // HTTP status, 0 if the protocol has none
	Code     string // the provider's error code, if any
	Message  string // the provider's message
	Err      error  // one of the Err… values above, or nil
}

func (e *APIError) Error() string {
	var b strings.Builder
	b.WriteString(e.Provider)
	b.WriteString(": ")
	if e.Message != "" {
		b.WriteString(e.Message)
	} else {
		b.WriteString("request failed")
	}
	if e.Code != "" {
		fmt.Fprintf(&b, " (%s)", e.Code)
	}
	if e.Status != 0 {
		fmt.Fprintf(&b, " [HTTP %d]", e.Status)
	}
	return b.String()
}

func (e *APIError) Unwrap() error { return e.Err }
