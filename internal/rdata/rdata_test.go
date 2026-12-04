package rdata

import (
	"strings"
	"testing"
)

func TestCanonical(t *testing.T) {
	const origin = "example.com."
	long := strings.Repeat("a", 300)
	for _, tc := range []struct{ typ, in, want string }{
		{"A", " 192.0.2.1 ", "192.0.2.1"},
		{"AAAA", "2001:0db8:0000::0001", "2001:db8::1"},
		{"CNAME", "Target.Example.NET.", "target.example.net."},
		{"CNAME", "www", "www.example.com."},
		{"CNAME", "@", "example.com."},
		{"MX", "10   mail", "10 mail.example.com."},
		{"MX", "0 .", "0 ."},
		{"SRV", "0 5 993 mail.example.com.", "0 5 993 mail.example.com."},
		{"CAA", `0 ISSUE "letsencrypt.org"`, `0 issue "letsencrypt.org"`},
		{"CAA", `128 iodef mailto:sec@example.com`, `128 iodef "mailto:sec@example.com"`},
		{"TLSA", "3 1 1 ABCD ef01", "3 1 1 abcdef01"},
		{"TXT", `"v=spf1 mx -all"`, `"v=spf1 mx -all"`},
		{"TXT", `unquoted`, `"unquoted"`},
		{"TXT", `"a" "b"`, `"a" "b"`},
		{"TXT", `"say \"hi\"" "back\\slash" "\195\164"`, `"say \"hi\"" "back\\slash" "\195\164"`},
		{"TXT", `"` + long + `"`, `"` + long[:255] + `" "` + long[255:] + `"`},
		{"NS", "ns1.example.net.", "ns1.example.net."},
	} {
		got, err := Canonical(tc.typ, tc.in, origin)
		if err != nil || got != tc.want {
			t.Errorf("Canonical(%s, %q) = %q, %v; want %q", tc.typ, tc.in, got, err, tc.want)
		}
	}
}

func TestCanonicalRejects(t *testing.T) {
	for _, tc := range []struct{ typ, in, origin string }{
		{"A", "2001:db8::1", "example.com."},
		{"A", "192.0.2.1 192.0.2.2", "example.com."},
		{"AAAA", "192.0.2.1", "example.com."},
		{"AAAA", "::ffff:192.0.2.1", "example.com."},
		{"CNAME", "mail", ""},
		{"CNAME", ".", "example.com."},
		{"CNAME", "bad name.", "example.com."},
		{"CNAME", "under_score_ok.but..empty.", "example.com."},
		{"MX", "70000 mail.", "example.com."},
		{"MX", "mail.", "example.com."},
		{"CAA", `0 issue`, "example.com."},
		{"CAA", `0 "issue" "x"`, "example.com."},
		{"TLSA", "3 1 1 xyz", "example.com."},
		{"TXT", "", "example.com."},
		{"TXT", `"open`, "example.com."},
		{"TXT", `"a""b"`, "example.com."},
		{"TXT", `( "a" )`, "example.com."},
		{"TXT", `"\999"`, "example.com."},
		{"HTTPS", "1 . alpn=h2", "example.com."},
		{"TXT", `v=spf1 mx -all`, "example.com."},
		{"TXT", `"a" b`, "example.com."},
		{"CNAME", `a\.b.example.com.`, "example.com."},
	} {
		if got, err := Canonical(tc.typ, tc.in, tc.origin); err == nil {
			t.Errorf("Canonical(%s, %q) = %q, want an error", tc.typ, tc.in, got)
		}
	}
}

func TestCompareKeyJoinsTXT(t *testing.T) {
	a, _ := Canonical("TXT", `"`+strings.Repeat("x", 300)+`"`, "")
	b, _ := Canonical("TXT", `"`+strings.Repeat("x", 100)+`" "`+strings.Repeat("x", 200)+`"`, "")
	if a == b || CompareKey("TXT", a) != CompareKey("TXT", b) {
		t.Fatalf("differently split TXT values do not compare equal:\n%s\n%s", a, b)
	}
}

func TestSplitters(t *testing.T) {
	if p, h, err := MX("10 mail.example.com."); err != nil || p != 10 || h != "mail.example.com." {
		t.Errorf("MX: %d %q %v", p, h, err)
	}
	if pr, w, port, tg, err := SRV("1 2 3 t.example."); err != nil || pr != 1 || w != 2 || port != 3 || tg != "t.example." {
		t.Errorf("SRV: %d %d %d %q %v", pr, w, port, tg, err)
	}
	if f, tag, v, err := CAA(`0 issue "a \"b\""`); err != nil || f != 0 || tag != "issue" || v != `a "b"` {
		t.Errorf("CAA: %d %q %q %v", f, tag, v, err)
	}
	if u, s, m, d, err := TLSA("3 1 1 abcd"); err != nil || u != 3 || s != 1 || m != 1 || d != "abcd" {
		t.Errorf("TLSA: %d %d %d %q %v", u, s, m, d, err)
	}
}

// FuzzCanonical: parsing never panics, and canonical values stay the same
// when parsed again.
func FuzzCanonical(f *testing.F) {
	for _, s := range []string{`"v=spf1 mx -all"`, `10 mail`, `0 issue "x"`, `3 1 1 ab`, `0 1 2 t.`, `"\065\"" x`, `192.0.2.1`} {
		f.Add("TXT", s)
		f.Add("MX", s)
	}
	f.Fuzz(func(t *testing.T, typ, value string) {
		for _, ty := range Types {
			c, err := Canonical(ty, value, "example.com.")
			if err != nil {
				continue
			}
			again, err := Canonical(ty, c, "example.com.")
			if err != nil || again != c {
				t.Fatalf("%s %q: canonical %q parses again as %q, %v", ty, value, c, again, err)
			}
			_ = CompareKey(ty, c)
		}
		_ = Collapse(value)
	})
}
