// Package memory is a Provider that keeps zones in memory, for tests of
// apps that use dnsprovider and as the reference for the conformance
// suite. Apply is atomic: either every change is made or none.
package memory

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/ownlabs-dev/dnsprovider"
)

// DefaultTTL is used when a set is created without a TTL.
const DefaultTTL = time.Hour

// Provider holds zones in memory. The zero value has no zones; use New.
type Provider struct {
	mu      sync.Mutex
	zones   map[string]map[dnsprovider.Key]dnsprovider.RecordSet
	applied int // calls to Apply that changed something
}

var _ dnsprovider.Provider = (*Provider)(nil)

// New returns a provider with the given zones, empty.
func New(zones ...string) *Provider {
	p := &Provider{zones: map[string]map[dnsprovider.Key]dnsprovider.RecordSet{}}
	for _, z := range zones {
		if err := p.AddZone(z); err != nil {
			panic(err)
		}
	}
	return p
}

// AddZone adds an empty zone; an existing zone is left as it is.
func (p *Provider) AddZone(zone string) error {
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.zones == nil {
		p.zones = map[string]map[dnsprovider.Key]dnsprovider.RecordSet{}
	}
	if _, ok := p.zones[z]; !ok {
		p.zones[z] = map[dnsprovider.Key]dnsprovider.RecordSet{}
	}
	return nil
}

// Applied returns how many calls to Apply changed something.
func (p *Provider) Applied() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.applied
}

func (p *Provider) Zones(ctx context.Context) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.zones))
	for z := range p.zones {
		out = append(out, z)
	}
	slices.Sort(out)
	return out, nil
}

func (p *Provider) RecordSets(ctx context.Context, zone string) ([]dnsprovider.RecordSet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	sets, ok := p.zones[z]
	if !ok {
		return nil, notFound(z)
	}
	out := make([]dnsprovider.RecordSet, 0, len(sets))
	for _, rs := range sets {
		rs.Values = slices.Clone(rs.Values)
		out = append(out, rs)
	}
	dnsprovider.SortRecordSets(out)
	return out, nil
}

func (p *Provider) Apply(ctx context.Context, zone string, changes []dnsprovider.Change) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	z, err := dnsprovider.Zone(zone)
	if err != nil {
		return err
	}
	changes, err = dnsprovider.CheckChanges(z, changes)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	sets, ok := p.zones[z]
	if !ok {
		return notFound(z)
	}
	next := make(map[dnsprovider.Key]dnsprovider.RecordSet, len(sets))
	for k, rs := range sets {
		next[k] = rs
	}
	for _, c := range changes {
		k := c.Key()
		old, exists := next[k]
		switch c.Kind() {
		case dnsprovider.Create, dnsprovider.Update:
			rs := *c.New
			rs.Values = slices.Clone(rs.Values)
			if rs.TTL == 0 {
				rs.TTL = DefaultTTL
				if exists {
					rs.TTL = old.TTL
				}
			}
			next[k] = rs
		case dnsprovider.Delete:
			delete(next, k)
		}
	}
	if err := cnameConflict(next); err != nil {
		return err
	}
	p.zones[z] = next
	if len(changes) > 0 {
		p.applied++
	}
	return nil
}

func cnameConflict(sets map[dnsprovider.Key]dnsprovider.RecordSet) error {
	names := map[string]int{}
	cname := map[string]bool{}
	for k := range sets {
		names[k.Name]++
		if k.Type == "CNAME" {
			cname[k.Name] = true
		}
	}
	for n := range cname {
		if names[n] > 1 {
			return &dnsprovider.APIError{Provider: "memory", Message: fmt.Sprintf("%s has a CNAME and other records", n), Err: dnsprovider.ErrInvalidRecord}
		}
	}
	return nil
}

func notFound(zone string) error {
	return &dnsprovider.APIError{Provider: "memory", Message: "zone " + zone + " not found", Err: dnsprovider.ErrZoneNotFound}
}
