---
type: Library Overview
title: dnsprovider
description: Go library that reads and changes DNS records at the provider hosting a zone, behind one interface, with Plan to show changes before applying them.
tags: [overview, dns, go]
resource: https://github.com/ownlabs-dev/dnsprovider
status: draft
sources:
  - id: readme
    resource: /README.md
    title: README.md
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
  - id: conversation
    resource: "design conversation with the maintainer, 2026-12-04; not published"
    title: Design conversation (OwnMail DNS, OwnDNS, naming)
    author: human:danielgtmn
    last_modified: 2026-12-04
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# What it is

One interface, `dnsprovider.Provider` (`Zones`, `RecordSets`, `Apply`), implemented for Hetzner, Cloudflare, deSEC and INWX, plus an in-memory provider for tests. An app describes the [record sets](/api/record-sets.md) it needs, [Plan](/api/plan.md) compares them with the zone and returns the changes to show, `Apply` makes them.[^readme]

Its first user is meant to be OwnMail: today OwnMail shows the DNS records a domain needs and never changes DNS itself; with dnsprovider it can set them, opt-in, after showing the changes.[^conversation] See [why a provider library and not an own nameserver](/decisions/provider-api-not-own-nameserver.md).

# What it is not

No zone creation, no registrar functions, no DNSSEC keys, no Cloudflare proxy settings, no waiting for propagation. It changes records in zones that exist.[^agents]

# Layout

| Path | Contents |
|---|---|
| `dnsprovider.go`, `plan.go`, `name.go`, `values.go` | the interface, record sets, Plan, names, TXT helpers |
| `internal/rdata/` | the value parser (zone file format per type) |
| `internal/httpx/` | shared JSON-over-HTTP client: retries, size limits, errors |
| `hetzner/`, `cloudflare/`, `desec/`, `inwx/` | one package per provider, each with an API fake and a live test |
| `memory/` | in-memory provider |
| `providertest/` | the [conformance suite](/testing/providertest.md) |
| `wiki/` | user documentation, synced to the GitHub wiki |

[^readme]: README.md
[^agents]: AGENTS.md
[^conversation]: Design conversation with the maintainer
