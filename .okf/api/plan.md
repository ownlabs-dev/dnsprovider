---
type: Algorithm
title: Plan
description: "dnsprovider.Plan: turns desired and current record sets into create/update/delete changes, touching only the sets it is given and comparing values by meaning."
tags: [api, plan]
resource: https://github.com/ownlabs-dev/dnsprovider/blob/main/plan.go
status: draft
sources:
  - id: code
    resource: /plan.go
    title: plan.go
  - id: tests
    resource: /plan_test.go
    title: plan_test.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Rules

* Only sets named in `desired` are looked at. Nothing else is changed or deleted, ever ([decision](/decisions/plan-touches-only-given-sets.md)).[^code]
* A desired set without values deletes the set if it exists.
* Values are compared by `rdata.CompareKey`: canonical form, order ignored, TXT strings joined and split again every 255 bytes, so a DKIM key a provider stores split differently counts as equal ([decision](/decisions/compare-by-meaning.md)).
* A desired TTL of 0 accepts any TTL; an update then keeps the current TTL, a create gets the provider default.
* Refused (`ErrInvalidRecord`): invalid sets, a set given twice, a desired state with a CNAME next to other records at the same name (counting current sets that are not replaced).
* Changes come sorted by name (`@` first) and type. Providers that apply changes one by one use `dnsprovider.InOrder` (deletes, then updates, then creates), so a CNAME can be swapped for other records without a moment where both exist. Planning again after a successful Apply returns no changes; the [conformance suite](/testing/providertest.md) checks this for every provider.[^tests]

[^code]: plan.go
[^tests]: plan_test.go
