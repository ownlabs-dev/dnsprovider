// Package rdata parses and writes record values in zone file
// (presentation) format, for the types dnsprovider supports. It is shared
// by the root package and the providers, which convert between this format
// and their own.
package rdata

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Types are the record types that can be written, in the order they are
// documented.
var Types = []string{"A", "AAAA", "CNAME", "MX", "TXT", "SRV", "CAA", "TLSA", "NS", "PTR"}

// Supported reports whether values of the type can be parsed and written.
func Supported(typ string) bool {
	for _, t := range Types {
		if t == typ {
			return true
		}
	}
	return false
}

// MaxStringLen is the longest character-string in a TXT or CAA value.
const MaxStringLen = 255

// Canonical parses a value of a supported type and returns it in canonical
// form: single spaces, absolute lower-case names with a trailing dot,
// addresses in their shortest form, TXT and CAA strings quoted with \"
// \\ and \DDD escapes, TXT strings over 255 bytes split. Names without a
// trailing dot are relative to origin (absolute, with a trailing dot), as
// in a zone file; "@" is origin itself. With an empty origin, relative
// names are an error.
func Canonical(typ, value, origin string) (string, error) {
	toks, err := tokenize(value)
	if err != nil {
		return "", err
	}
	switch typ {
	case "A", "AAAA":
		if err := count(toks, 1); err != nil {
			return "", err
		}
		a, err := netip.ParseAddr(toks[0].text)
		if err != nil || toks[0].quoted || a.Zone() != "" {
			return "", fmt.Errorf("%q is not an IP address", value)
		}
		if typ == "A" && !a.Is4() {
			return "", fmt.Errorf("%q is not an IPv4 address", value)
		}
		if typ == "AAAA" && (!a.Is6() || a.Is4In6()) {
			return "", fmt.Errorf("%q is not an IPv6 address", value)
		}
		return a.String(), nil
	case "CNAME", "NS", "PTR":
		if err := count(toks, 1); err != nil {
			return "", err
		}
		return host(toks[0], origin, false)
	case "MX":
		if err := count(toks, 2); err != nil {
			return "", err
		}
		pref, err := number(toks[0], 16)
		if err != nil {
			return "", err
		}
		h, err := host(toks[1], origin, true)
		if err != nil {
			return "", err
		}
		return pref + " " + h, nil
	case "SRV":
		if err := count(toks, 4); err != nil {
			return "", err
		}
		var nums [3]string
		for i := range nums {
			if nums[i], err = number(toks[i], 16); err != nil {
				return "", err
			}
		}
		h, err := host(toks[3], origin, true)
		if err != nil {
			return "", err
		}
		return strings.Join(nums[:], " ") + " " + h, nil
	case "CAA":
		if err := count(toks, 3); err != nil {
			return "", err
		}
		flags, err := number(toks[0], 8)
		if err != nil {
			return "", err
		}
		tag := strings.ToLower(toks[1].text)
		if tag == "" || toks[1].quoted || !alnum(tag) {
			return "", fmt.Errorf("CAA tag %q is not letters and digits", toks[1].text)
		}
		if len(toks[2].text) > MaxStringLen {
			return "", fmt.Errorf("CAA value is longer than %d bytes", MaxStringLen)
		}
		return flags + " " + tag + " " + Quote(toks[2].text), nil
	case "TLSA":
		if len(toks) < 4 {
			return "", fmt.Errorf("%q needs usage, selector, matching type and data", value)
		}
		var nums [3]string
		for i := range nums {
			if nums[i], err = number(toks[i], 8); err != nil {
				return "", err
			}
		}
		var data strings.Builder
		for _, t := range toks[3:] {
			if t.quoted {
				return "", fmt.Errorf("TLSA data must be hexadecimal, not a quoted string")
			}
			data.WriteString(strings.ToLower(t.text))
		}
		if _, err := hex.DecodeString(data.String()); err != nil || data.Len() == 0 {
			return "", fmt.Errorf("TLSA data %q is not hexadecimal", data.String())
		}
		return strings.Join(nums[:], " ") + " " + data.String(), nil
	case "TXT":
		if len(toks) == 0 {
			return "", errors.New("TXT value is empty")
		}
		strs := make([]string, len(toks))
		for i, t := range toks {
			// "v=spf1 mx -all" written without quotes would be three
			// strings that receivers join to "v=spf1mx-all": refuse it.
			if !t.quoted && len(toks) > 1 {
				return "", errors.New("TXT text with spaces must be quoted (QuoteTXT does it)")
			}
			strs[i] = t.text
		}
		return QuoteTXT(strs), nil
	}
	return "", fmt.Errorf("record type %s is not supported", typ)
}

// Collapse returns a value of a type that is not parsed with runs of
// spaces outside quotes reduced to one, for comparing.
func Collapse(value string) string {
	toks, err := tokenize(value)
	if err != nil {
		return strings.Join(strings.Fields(value), " ")
	}
	parts := make([]string, len(toks))
	for i, t := range toks {
		if t.quoted {
			parts[i] = Quote(t.text)
		} else {
			parts[i] = t.raw
		}
	}
	return strings.Join(parts, " ")
}

// CompareKey returns what two canonical values are compared by. For TXT,
// the strings are joined and split again every 255 bytes, so that
// providers that store a long string split (or joined) differently still
// count as equal: receivers of SPF, DKIM and DMARC records join them too.
func CompareKey(typ, canonical string) string {
	if typ != "TXT" {
		return canonical
	}
	strs, err := Strings(canonical)
	if err != nil {
		return canonical
	}
	return QuoteTXT([]string{strings.Join(strs, "")})
}

// Quote returns s as one quoted character-string.
func Quote(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c > 0x7e:
			fmt.Fprintf(&b, "\\%03d", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// QuoteTXT returns the strings as a canonical TXT value: each quoted,
// strings over 255 bytes split, separated by single spaces. No strings
// gives one empty string.
func QuoteTXT(strs []string) string {
	var parts []string
	for _, s := range strs {
		for len(s) > MaxStringLen {
			parts = append(parts, Quote(s[:MaxStringLen]))
			s = s[MaxStringLen:]
		}
		parts = append(parts, Quote(s))
	}
	if len(parts) == 0 {
		return `""`
	}
	return strings.Join(parts, " ")
}

// Strings returns the unescaped character-strings of a TXT value.
func Strings(value string) ([]string, error) {
	toks, err := tokenize(value)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.text
	}
	return out, nil
}

// MX splits a canonical MX value.
func MX(value string) (pref uint16, host string, err error) {
	f := strings.Fields(value)
	if len(f) != 2 {
		return 0, "", fmt.Errorf("MX value %q is not canonical", value)
	}
	p, err := strconv.ParseUint(f[0], 10, 16)
	return uint16(p), f[1], err
}

// SRV splits a canonical SRV value.
func SRV(value string) (priority, weight, port uint16, target string, err error) {
	f := strings.Fields(value)
	if len(f) != 4 {
		return 0, 0, 0, "", fmt.Errorf("SRV value %q is not canonical", value)
	}
	var n [3]uint64
	for i := range n {
		if n[i], err = strconv.ParseUint(f[i], 10, 16); err != nil {
			return 0, 0, 0, "", err
		}
	}
	return uint16(n[0]), uint16(n[1]), uint16(n[2]), f[3], nil
}

// CAA splits a canonical CAA value; value is unquoted.
func CAA(v string) (flags uint8, tag, value string, err error) {
	toks, err := tokenize(v)
	if err != nil || len(toks) != 3 {
		return 0, "", "", fmt.Errorf("CAA value %q is not canonical", v)
	}
	f, err := strconv.ParseUint(toks[0].text, 10, 8)
	return uint8(f), toks[1].text, toks[2].text, err
}

// TLSA splits a canonical TLSA value.
func TLSA(value string) (usage, selector, matching uint8, data string, err error) {
	f := strings.Fields(value)
	if len(f) != 4 {
		return 0, 0, 0, "", fmt.Errorf("TLSA value %q is not canonical", value)
	}
	var n [3]uint64
	for i := range n {
		if n[i], err = strconv.ParseUint(f[i], 10, 8); err != nil {
			return 0, 0, 0, "", err
		}
	}
	return uint8(n[0]), uint8(n[1]), uint8(n[2]), f[3], nil
}

// ValidDomain checks lower-case ASCII labels of 1 to 63 characters
// (letters, digits, "-" and "_"), without a trailing dot, at most 253
// characters in total. With wildcard, the first label may be "*".
func ValidDomain(s string, wildcard bool) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	for i, label := range strings.Split(s, ".") {
		if label == "*" && i == 0 && wildcard {
			continue
		}
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		for j := 0; j < len(label); j++ {
			c := label[j]
			if !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

func count(toks []token, n int) error {
	if len(toks) != n {
		return fmt.Errorf("expected %d fields, got %d", n, len(toks))
	}
	return nil
}

func number(t token, bits int) (string, error) {
	if t.quoted {
		return "", fmt.Errorf("%q is not a number", t.text)
	}
	n, err := strconv.ParseUint(t.text, 10, bits)
	if err != nil {
		return "", fmt.Errorf("%q is not a number from 0 to %d", t.text, uint64(1)<<bits-1)
	}
	return strconv.FormatUint(n, 10), nil
}

// host returns an absolute lower-case name with a trailing dot. root
// allows "." (no host: null MX, SRV "not available").
func host(t token, origin string, root bool) (string, error) {
	if t.quoted {
		return "", fmt.Errorf("%q: a name must not be quoted", t.text)
	}
	if strings.Contains(t.raw, `\`) {
		return "", fmt.Errorf("%q: escapes in names are not supported", t.raw)
	}
	h := strings.ToLower(t.text)
	if h == "." {
		if root {
			return ".", nil
		}
		return "", errors.New(`"." is not a host name here`)
	}
	switch {
	case h == "@":
		h = origin
	case !strings.HasSuffix(h, "."):
		if origin == "" {
			return "", fmt.Errorf("%q must be absolute, with a trailing dot", t.text)
		}
		h = h + "." + origin
	}
	if h == "" || !ValidDomain(strings.TrimSuffix(h, "."), false) {
		return "", fmt.Errorf("%q is not a valid host name", t.text)
	}
	return h, nil
}

func alnum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9') {
			return false
		}
	}
	return true
}

type token struct {
	text   string // unescaped
	raw    string // as written (unquoted tokens only)
	quoted bool
}

// tokenize splits a value at spaces and tabs, with quoted strings and
// backslash escapes (\X and \DDD). Parentheses and comments, which only
// make sense in a zone file, are not supported.
func tokenize(s string) ([]token, error) {
	var toks []token
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' {
			i++
			continue
		}
		if c == '\n' || c == '\r' || c == '(' || c == ')' || c == ';' {
			return nil, fmt.Errorf("unexpected %q in value", c)
		}
		quoted := c == '"'
		start := i
		if quoted {
			i++
		}
		var b strings.Builder
		closed := false
		for i < len(s) {
			c = s[i]
			if quoted && c == '"' {
				i++
				closed = true
				break
			}
			if !quoted && (c == ' ' || c == '\t') {
				break
			}
			if c == '\n' || c == '\r' {
				return nil, errors.New("line break in value")
			}
			if !quoted && (c == '"' || c == '(' || c == ')' || c == ';') {
				return nil, fmt.Errorf("unexpected %q in value", c)
			}
			if c != '\\' {
				b.WriteByte(c)
				i++
				continue
			}
			i++
			if i >= len(s) {
				return nil, errors.New("value ends with a backslash")
			}
			if isDigit(s[i]) {
				if i+3 > len(s) || !isDigit(s[i+1]) || !isDigit(s[i+2]) {
					return nil, errors.New(`\DDD escape needs three digits`)
				}
				n, _ := strconv.Atoi(s[i : i+3])
				if n > 255 {
					return nil, fmt.Errorf(`\%s is not a byte`, s[i:i+3])
				}
				b.WriteByte(byte(n))
				i += 3
				continue
			}
			b.WriteByte(s[i])
			i++
		}
		if quoted && !closed {
			return nil, errors.New("quote not closed")
		}
		toks = append(toks, token{text: b.String(), raw: s[start:i], quoted: quoted})
		if quoted && i < len(s) && s[i] != ' ' && s[i] != '\t' {
			return nil, errors.New("missing space after a quoted string")
		}
	}
	return toks, nil
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }
