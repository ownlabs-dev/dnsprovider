---
type: Provider Integration
title: Hetzner
description: "hetzner package: DNS zones of the Hetzner Cloud API (api.hetzner.cloud/v1/zones), record sets in zone file format, actions polled until done."
tags: [provider, hetzner]
resource: https://github.com/ownlabs-dev/dnsprovider/tree/main/hetzner
status: draft
sources:
  - id: spec
    resource: https://docs.hetzner.cloud/cloud.spec.json
    title: Hetzner Cloud API OpenAPI document
    author: org:hetzner
    last_modified: 2026-12-04
  - id: libdns
    resource: https://github.com/libdns/hetzner
    title: libdns/hetzner (TXT values quoted)
  - id: code
    resource: /hetzner/hetzner.go
    title: hetzner.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Wire format

* Base `https://api.hetzner.cloud/v1`, `Authorization: Bearer <project token>`.[^spec]
* `GET /zones?mode=primary`, `GET /zones/{zone}/rrsets` with `page`/`per_page` (max 100) and `meta.pagination.next_page`.
* Create `POST /zones/{zone}/rrsets {name, type, ttl|null, records:[{value}]}`; change values `POST …/rrsets/{name}/{type}/actions/set_records`; TTL `…/actions/change_ttl`; delete `DELETE …/rrsets/{name}/{type}`. Each returns an action; the provider polls `GET /zones/actions/{id}` (500 ms doubling to 5 s) until `success` or `error`.[^code]
* Names relative, `@` for the apex; values in zone file format, TXT quoted.[^libdns] Values read without a trailing dot are treated as relative to the zone.
* TTL ≥ 60 s; `ttl: null` = zone default. Errors `{"error":{"code","message"}}`; `not_found` on zone-level requests is `ErrZoneNotFound`.

# Behaviour

Not atomic: one request per change in `dnsprovider.InOrder` (deletes, updates, creates), stops at the first error. A DELETE answered `not_found` counts as done (a retried delete). `set_records` drops record comments. Only primary zones.

[^spec]: Hetzner Cloud API OpenAPI document
[^libdns]: libdns/hetzner
[^code]: hetzner.go
