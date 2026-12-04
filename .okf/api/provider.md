---
type: Go Interface
title: Provider interface
description: "dnsprovider.Provider: Zones, RecordSets and Apply, implemented once per DNS provider."
tags: [api, interface]
resource: https://github.com/ownlabs-dev/dnsprovider/blob/main/dnsprovider.go
status: draft
sources:
  - id: code
    resource: /dnsprovider.go
    title: dnsprovider.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Schema

```go
type Provider interface {
	Zones(ctx) ([]string, error)                       // zones the credentials can change, sorted
	RecordSets(ctx, zone) ([]RecordSet, error)         // canonical, sorted, without SOA
	Apply(ctx, zone string, changes []Change) error    // usually Plan's result
}
type Change struct{ Old, New *RecordSet }              // Old nil: create; New nil: delete
```

Zone names are lower case without a trailing dot. Implementations are safe for concurrent use.[^code]

# Promises

* `RecordSets` returns [canonical sets](/api/record-sets.md); types the parser does not know keep the provider's values. A missing zone is `ErrZoneNotFound` ([errors](/api/errors.md)).
* `Apply` checks every change with `dnsprovider.CheckChanges` before the first request: valid, supported, no set twice, the provider's TTL limits.
* Whether `Apply` is atomic depends on the provider (see [providers](/providers/)); after an error, read and plan again.
* Every provider passes the [conformance suite](/testing/providertest.md).

`dnsprovider.Sync` runs RecordSets, Plan and Apply in one call.

[^code]: dnsprovider.go
