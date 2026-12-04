package dnsprovider

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/dnsprovider/internal/rdata"
)

// SupportedTypes are the record types Canonical, Plan and the providers can
// write: A, AAAA, CNAME, MX, TXT, SRV, CAA, TLSA, NS and PTR.
func SupportedTypes() []string { return slices.Clone(rdata.Types) }

// maxTTL is the largest TTL DNS allows (2^31-1 seconds).
const maxTTL = (1<<31 - 1) * time.Second

// Canonical checks a record set and returns it in canonical form: name
// relative to the zone and lower case ("@" for the zone; an absolute name
// with a trailing dot is made relative), type in upper case, values parsed
// and written the same way every time (see RecordSet.Values), sorted and
// without duplicates. Names in values may be relative to the zone, as in a
// zone file: "10 mail" becomes "10 mail.example.com.".
//
// A set without values is valid: in Plan it means "delete this set".
// Errors wrap ErrInvalidRecord or ErrUnsupportedType.
func Canonical(zone string, rs RecordSet) (RecordSet, error) {
	z, err := Zone(zone)
	if err != nil {
		return RecordSet{}, err
	}
	name, err := canonicalName(rs.Name, z)
	if err != nil {
		return RecordSet{}, err
	}
	typ := strings.ToUpper(strings.TrimSpace(rs.Type))
	if !rdata.Supported(typ) {
		return RecordSet{}, fmt.Errorf("%w: %s %q", ErrUnsupportedType, name, rs.Type)
	}
	if rs.TTL < 0 || rs.TTL%time.Second != 0 || rs.TTL > maxTTL {
		return RecordSet{}, fmt.Errorf("%w: %s %s: TTL %v is not a whole number of seconds from 0 to 2147483647", ErrInvalidRecord, name, typ, rs.TTL)
	}
	out := RecordSet{Name: name, Type: typ, TTL: rs.TTL, Values: make([]string, 0, len(rs.Values))}
	for _, v := range rs.Values {
		c, err := rdata.Canonical(typ, v, z+".")
		if err != nil {
			return RecordSet{}, fmt.Errorf("%w: %s %s: %v", ErrInvalidRecord, name, typ, err)
		}
		out.Values = append(out.Values, c)
	}
	slices.Sort(out.Values)
	out.Values = slices.Compact(out.Values)
	if typ == "CNAME" {
		if len(out.Values) > 1 {
			return RecordSet{}, fmt.Errorf("%w: %s CNAME: a name can point to only one other name", ErrInvalidRecord, name)
		}
		if name == "@" && len(out.Values) > 0 {
			return RecordSet{}, fmt.Errorf("%w: the zone itself cannot be a CNAME", ErrInvalidRecord)
		}
	}
	return out, nil
}

func canonicalName(name, zone string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if strings.HasSuffix(n, ".") {
		rel, ok := Relative(n, zone)
		if !ok {
			return "", fmt.Errorf("%w: name %q is not in zone %s", ErrInvalidRecord, name, zone)
		}
		n = rel
	}
	if n == "" {
		n = "@"
	}
	if !validRelativeName(n, zone) {
		return "", fmt.Errorf("%w: %q is not a valid record name", ErrInvalidRecord, name)
	}
	return n, nil
}

// fromProvider brings a set read from a provider into canonical form. Types
// that are not parsed (or values that do not parse) keep their values,
// with runs of spaces reduced.
func fromProvider(zone string, rs RecordSet) RecordSet {
	if c, err := Canonical(zone, rs); err == nil {
		return c
	}
	out := RecordSet{Name: rs.Name, Type: strings.ToUpper(rs.Type), TTL: rs.TTL}
	if n, err := canonicalName(rs.Name, zone); err == nil {
		out.Name = n
	}
	for _, v := range rs.Values {
		out.Values = append(out.Values, rdata.Collapse(v))
	}
	slices.Sort(out.Values)
	out.Values = slices.Compact(out.Values)
	return out
}

// Plan compares the record sets a zone should have (desired) with what it
// has (current, as returned by Provider.RecordSets) and returns the changes
// that get it there, sorted by name and type. Only the sets in desired are
// looked at: a set that is not mentioned is never changed or deleted. A
// desired set without values deletes the set if it exists.
//
// Values are compared by meaning: TXT strings that a provider stores split
// differently count as equal. A desired TTL of zero accepts any TTL; an
// update then keeps the current one.
//
// Plan refuses desired sets that are invalid, appear twice, or would put a
// CNAME next to other records of the same name.
func Plan(zone string, current, desired []RecordSet) ([]Change, error) {
	z, err := Zone(zone)
	if err != nil {
		return nil, err
	}
	have := make(map[Key]RecordSet, len(current))
	for _, rs := range current {
		c := fromProvider(z, rs)
		if old, ok := have[c.Key()]; ok {
			c.Values = append(c.Values, old.Values...)
			slices.Sort(c.Values)
			c.Values = slices.Compact(c.Values)
			c.TTL = min(c.TTL, old.TTL)
		}
		have[c.Key()] = c
	}
	want := make(map[Key]RecordSet, len(desired))
	var changes []Change
	for _, rs := range desired {
		d, err := Canonical(z, rs)
		if err != nil {
			return nil, err
		}
		if _, dup := want[d.Key()]; dup {
			return nil, fmt.Errorf("%w: %s %s appears twice", ErrInvalidRecord, d.Name, d.Type)
		}
		want[d.Key()] = d
		cur, exists := have[d.Key()]
		switch {
		case len(d.Values) == 0:
			if exists {
				old := cur
				changes = append(changes, Change{Old: &old})
			}
		case !exists:
			d := d
			changes = append(changes, Change{New: &d})
		case !equal(cur, d):
			if d.TTL == 0 {
				d.TTL = cur.TTL
			}
			old, d := cur, d
			changes = append(changes, Change{Old: &old, New: &d})
		}
	}
	if err := checkCNAMEs(have, want); err != nil {
		return nil, err
	}
	slices.SortFunc(changes, func(a, b Change) int { return compareKeys(a.Key(), b.Key()) })
	return changes, nil
}

// checkCNAMEs refuses a desired state where a name has a CNAME and other
// records: DNS does not allow it, and providers reject it, often after
// part of the changes was made.
func checkCNAMEs(have, want map[Key]RecordSet) error {
	types := map[string][]string{}
	add := func(k Key, rs RecordSet) {
		if len(rs.Values) > 0 {
			types[k.Name] = append(types[k.Name], k.Type)
		}
	}
	for k, rs := range want {
		add(k, rs)
	}
	for k, rs := range have {
		if _, overridden := want[k]; !overridden {
			if nameTouched(want, k.Name) {
				add(k, rs)
			}
		}
	}
	for name, ts := range types {
		if len(ts) > 1 && slices.Contains(ts, "CNAME") {
			slices.Sort(ts)
			return fmt.Errorf("%w: %s would have a CNAME next to other records (%s)", ErrInvalidRecord, name, strings.Join(ts, ", "))
		}
	}
	return nil
}

func nameTouched(want map[Key]RecordSet, name string) bool {
	for k := range want {
		if k.Name == name {
			return true
		}
	}
	return false
}

func equal(cur, d RecordSet) bool {
	if d.TTL != 0 && d.TTL != cur.TTL {
		return false
	}
	return slices.Equal(valueKeys(cur), valueKeys(d))
}

func valueKeys(rs RecordSet) []string {
	keys := make([]string, len(rs.Values))
	for i, v := range rs.Values {
		keys[i] = rdata.CompareKey(rs.Type, v)
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func compareKeys(a, b Key) int {
	if c := strings.Compare(sortName(a.Name), sortName(b.Name)); c != 0 {
		return c
	}
	return strings.Compare(a.Type, b.Type)
}

// sortName puts the zone itself first.
func sortName(n string) string {
	if n == "@" {
		return ""
	}
	return n
}

// SortRecordSets sorts sets by name ("@" first) and type, as RecordSets
// returns them.
func SortRecordSets(sets []RecordSet) {
	slices.SortFunc(sets, func(a, b RecordSet) int { return compareKeys(a.Key(), b.Key()) })
}

// CheckChanges is for providers: it checks the changes given to Apply and
// returns them with New in canonical form. Every change must create,
// update or delete one supported set, and no set may appear twice.
func CheckChanges(zone string, changes []Change) ([]Change, error) {
	z, err := Zone(zone)
	if err != nil {
		return nil, err
	}
	seen := map[Key]bool{}
	out := make([]Change, 0, len(changes))
	for _, c := range changes {
		if c.Kind() == 0 {
			return nil, fmt.Errorf("%w: a change needs Old, New or both", ErrInvalidRecord)
		}
		var n *RecordSet
		if c.New != nil {
			rs, err := Canonical(z, *c.New)
			if err != nil {
				return nil, err
			}
			if len(rs.Values) == 0 {
				return nil, fmt.Errorf("%w: %s %s: a set needs at least one value (delete it instead)", ErrInvalidRecord, rs.Name, rs.Type)
			}
			n = &rs
		}
		var o *RecordSet
		if c.Old != nil {
			rs := fromProvider(z, *c.Old)
			o = &rs
		}
		if o != nil && n != nil && o.Key() != n.Key() {
			return nil, fmt.Errorf("%w: a change cannot rename %s %s to %s %s", ErrInvalidRecord, o.Name, o.Type, n.Name, n.Type)
		}
		k := Change{Old: o, New: n}.Key()
		if !rdata.Supported(k.Type) {
			return nil, fmt.Errorf("%w: %s %s", ErrUnsupportedType, k.Name, k.Type)
		}
		if seen[k] {
			return nil, fmt.Errorf("%w: %s %s is changed twice", ErrInvalidRecord, k.Name, k.Type)
		}
		seen[k] = true
		out = append(out, Change{Old: o, New: n})
	}
	return out, nil
}

// InOrder returns the changes in the order a provider that makes them one
// by one should follow: deletes first, then updates, then creates, each
// group sorted by name and type. A name then never holds a CNAME next to
// another record in between, for example when a CNAME is replaced by an A
// record or the other way round.
func InOrder(changes []Change) []Change {
	out := slices.Clone(changes)
	rank := map[ChangeKind]int{Delete: 0, Update: 1, Create: 2}
	slices.SortStableFunc(out, func(a, b Change) int {
		if d := rank[a.Kind()] - rank[b.Kind()]; d != 0 {
			return d
		}
		return compareKeys(a.Key(), b.Key())
	})
	return out
}

// Sync reads the zone, plans the changes to desired and applies them. It
// returns the changes it made (none if the zone already matches). Use Plan
// and Apply separately to show the changes first.
func Sync(ctx context.Context, p Provider, zone string, desired []RecordSet) ([]Change, error) {
	cur, err := p.RecordSets(ctx, zone)
	if err != nil {
		return nil, err
	}
	changes, err := Plan(zone, cur, desired)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	if err := p.Apply(ctx, zone, changes); err != nil {
		return nil, err
	}
	return changes, nil
}
