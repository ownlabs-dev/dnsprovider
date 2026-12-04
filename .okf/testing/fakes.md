---
type: Test Fixture
title: API fakes
description: "Each provider's fake_test.go imitates its API as documented; fakes encode our reading of the docs, so live runs are the check on them."
tags: [testing, fakes]
status: draft
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Rules

* Each fake names its source in a comment: Hetzner and Cloudflare their OpenAPI documents, deSEC its docs, INWX libdns/inwx (no published description).[^agents]
* Fakes are strict where the docs are: unknown JSON fields rejected (Hetzner, Cloudflare batch), names without trailing dots, quoted TXT where required, TTL limits, paging forced with small pages, auth checked, `@` refused in deSEC bodies, `ttl` required for new deSEC sets.
* When a live run shows the real API differs, fix the fake first so the test catches it, then the provider.[^agents]

Fakes cannot prove the real wire format: see [open gaps](/process/open-gaps.md).

[^agents]: AGENTS.md
