---
type: Decision
title: Compare by meaning
description: Values are compared in canonical form, unordered, with TXT strings joined and re-split, so planning after apply finds nothing.
tags: [decision, plan]
sources:
  - id: rdata
    resource: /internal/rdata/rdata.go
    title: internal/rdata (CompareKey)
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Decision

Providers return values in their own spelling: addresses expanded, names in other case, long TXT split at different points (deSEC and Cloudflare split automatically, INWX stores the joined text). Comparing strings would show changes forever. `rdata.CompareKey` compares canonical values, and for TXT the joined text split every 255 bytes — what SPF, DKIM and DMARC receivers see.[^rdata]

# Consequences

Writing stays faithful (the strings the app gave are sent), only comparison joins. A TXT record whose string boundaries carry meaning would not see a change of boundaries alone; no record OwnMail writes is like that.

[^rdata]: internal/rdata
