---
type: Provider Integration
title: Memory
description: "memory package: zones in memory, atomic Apply, the reference implementation and the provider for app tests."
tags: [provider, testing]
resource: https://github.com/ownlabs-dev/dnsprovider/tree/main/memory
status: draft
sources:
  - id: code
    resource: /memory/memory.go
    title: memory.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Behaviour

`memory.New(zones...)` keeps canonical sets per zone. `Apply` validates with `CheckChanges`, builds the next state, refuses a CNAME next to other records, and swaps the state in at once. Default TTL one hour; `Applied()` counts calls that changed something. It passes the [conformance suite](/testing/providertest.md) and is what apps use in their own tests.[^code]

[^code]: memory.go
