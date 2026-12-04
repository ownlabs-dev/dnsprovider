# Record sets and values

A `RecordSet` is all records of one name and type: the three MX records of a domain are one set with three values. Every provider is read and written in sets, also those that keep single records (Cloudflare, INWX).

## Names

Names are relative to the zone, lower case: `@` for the zone itself, `www`, `_dmarc`, `mail._domainkey`, `*.dev`. An absolute name with a trailing dot (`www.example.com.`) is made relative. Zone and record names must be ASCII: convert internationalised names to Punycode first (`golang.org/x/net/idna`).

## Values

Values are written as in a zone file, one per record:

| Type | Value | Notes |
|---|---|---|
| A | `192.0.2.1` | |
| AAAA | `2001:db8::1` | written in the shortest form |
| CNAME | `target.example.net.` | one per name, not at `@`, not next to other records |
| MX | `10 mail.example.com.` | `0 .` for "no mail" (RFC 7505) |
| TXT | `"v=spf1 mx -all"` | quoted; strings over 255 bytes are split; use `QuoteTXT`. Unquoted text with spaces is refused: it would be several strings that receivers join without the spaces |
| SRV | `0 1 993 mail.example.com.` | priority, weight, port, target |
| CAA | `0 issue "letsencrypt.org"` | flags, tag, quoted value |
| TLSA | `3 1 1 abcdef…` | usage, selector, matching type, hex data |
| NS | `ns1.example.net.` | for delegating a sub-zone |
| PTR | `host.example.com.` | |

Names in values may be relative to the zone, as in a zone file: `10 mail` becomes `10 mail.example.com.`, `@` is the zone itself. Names with a trailing dot are absolute.

`dnsprovider.Canonical` checks a set and returns it in canonical form: single spaces, absolute lower-case names, the shortest address form, escaped and split TXT strings, values sorted and without duplicates. `RecordSets` returns canonical sets, and `Apply` receives them, so apps can compare values as strings.

Other types (HTTPS, SVCB, DS, SSHFP, …) are returned by `RecordSets` with their values as the provider gave them, and `Plan` leaves them alone, but they cannot be written: `ErrUnsupportedType`.

## How sets are compared

`Plan` compares by meaning:

- names and addresses as above, in canonical form;
- TXT values by their joined text: a DKIM key the provider stores as `"aaa…" "bbb…"` equals one given as a single long string, as receivers of SPF, DKIM and DMARC join the strings;
- the order of values does not matter;
- a desired TTL of 0 accepts any TTL. An update then keeps the current TTL; a new set gets the provider's default.

## TTL

TTLs are whole seconds. Each provider has its limits (see [[Providers|Providers]]); a TTL outside them is refused before any request, with `ErrInvalidRecord`.
