---
type: Test Suite
title: Conformance suite (providertest)
description: "providertest.Run: create, read back, update values and TTLs, delete, and check nothing else changed, below a random test label."
tags: [testing, conformance]
resource: https://github.com/ownlabs-dev/dnsprovider/tree/main/providertest
status: draft
sources:
  - id: code
    resource: /providertest/providertest.go
    title: providertest.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Steps

1. `Zones` lists the zone; `RecordSets` of a missing zone is `ErrZoneNotFound`.
2. Create sets of every writable type (A with two values, AAAA, CNAME, MX, two TXT values, a 450-byte DKIM-like TXT, SRV, CAA, TLSA, NS) below `dnsprovider-test-<6 hex>`.
3. Update values (A, MX, TXT) with TTL 0 (kept), then a TTL alone, then delete CNAME and NS, then swap a CNAME for an A record and back in one Apply each.
4. After every Apply, planning again must find no changes; every read-back must equal what was written.
5. Sets outside the test label must be the same before and after; cleanup deletes everything below the label.[^code]

`Options` sets TTLs (deSEC needs at least the domain minimum) and a timeout. Runs against the [fakes](/testing/fakes.md) in `make test` and against real APIs with `-tags live`.

[^code]: providertest.go
