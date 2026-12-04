package dnsprovider

import (
	"fmt"
	"strings"

	"github.com/ownlabs-dev/dnsprovider/internal/rdata"
)

// Zone checks a zone name and returns it lower case without a trailing
// dot. Names must be ASCII: convert internationalised names to Punycode
// ("xn--…") first, for example with golang.org/x/net/idna.
func Zone(zone string) (string, error) {
	z := strings.ToLower(strings.TrimSuffix(zone, "."))
	if z == "" || !validDomain(z, false) {
		return "", fmt.Errorf("%w: zone %q is not a valid domain name", ErrInvalidRecord, zone)
	}
	return z, nil
}

// Absolute returns the fully qualified name of a name relative to the
// zone, with a trailing dot: Absolute("www", "example.com") is
// "www.example.com.", Absolute("@", "example.com") is "example.com.".
func Absolute(name, zone string) string {
	zone = strings.TrimSuffix(strings.ToLower(zone), ".")
	if name == "@" || name == "" {
		return zone + "."
	}
	return strings.ToLower(name) + "." + zone + "."
}

// Relative returns the name of an absolute name relative to the zone ("@"
// for the zone itself). The trailing dot is optional. ok is false if the
// name is not in the zone.
func Relative(fqdn, zone string) (name string, ok bool) {
	n := strings.ToLower(strings.TrimSuffix(fqdn, "."))
	z := strings.ToLower(strings.TrimSuffix(zone, "."))
	if n == z {
		return "@", true
	}
	if rel, found := strings.CutSuffix(n, "."+z); found && rel != "" {
		return rel, true
	}
	return "", false
}

// validRelativeName checks a canonical relative record name (lower case,
// "@" or labels) and that the absolute name fits into 253 characters.
func validRelativeName(name, zone string) bool {
	if name == "@" {
		return true
	}
	if !validDomain(name, true) {
		return false
	}
	return len(name)+1+len(zone) <= 253
}

func validDomain(s string, wildcard bool) bool { return rdata.ValidDomain(s, wildcard) }
