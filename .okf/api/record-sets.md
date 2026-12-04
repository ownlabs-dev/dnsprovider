---
type: Data Model
title: Record sets and values
description: "RecordSet: all records of one name and type, values in zone file format, brought into one canonical form by dnsprovider.Canonical."
tags: [api, records, parsing]
resource: https://github.com/ownlabs-dev/dnsprovider/blob/main/plan.go
status: draft
sources:
  - id: code
    resource: /plan.go
    title: plan.go (Canonical)
  - id: rdata
    resource: /internal/rdata/rdata.go
    title: internal/rdata
  - id: wiki
    resource: /wiki/Record-Sets-and-Values.md
    title: "Wiki: Record sets and values"
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Schema

```go
type RecordSet struct {
	Name   string        // relative, lower case: "@", "www", "_dmarc", "*.dev"
	Type   string        // upper case
	TTL    time.Duration // whole seconds; 0 = provider default (create) / keep (Plan)
	Values []string      // zone file format, one per record
}
```

# Canonical form

`dnsprovider.Canonical(zone, rs)` parses each value for its type and writes it one way: single spaces, absolute lower-case names with a trailing dot, the shortest address form, TXT and CAA strings quoted with `\"`, `\\` and `\DDD` escapes, TXT strings over 255 bytes split; values sorted and deduplicated.[^rdata] Names in values may be relative to the zone, as in a zone file (`10 mail` → `10 mail.example.com.`). Zone and record names must be ASCII (Punycode).[^code]

Writable types: A, AAAA, CNAME, MX, TXT, SRV, CAA, TLSA, NS, PTR. Others are read with the provider's values and refused for writing with `ErrUnsupportedType`. A CNAME may have one value and not be at `@`. Unquoted TXT text with spaces is refused (it would be several strings, joined by receivers without the spaces); escapes in host names are refused.[^code]

A set without values is valid: in [Plan](/api/plan.md) it means "delete this set".

# Examples

| Type | Canonical value |
|---|---|
| MX | `10 mail.example.com.` (`0 .` = null MX) |
| TXT | `"v=spf1 mx -all"`, long keys as `"…255 bytes…" "…rest…"` |
| SRV | `0 1 993 mail.example.com.` |
| CAA | `0 issue "letsencrypt.org"` |
| TLSA | `3 1 1 abcdef…` |

`dnsprovider.QuoteTXT(text)` builds a TXT value from plain text.[^wiki]

[^code]: plan.go
[^rdata]: internal/rdata
[^wiki]: Wiki: Record sets and values
