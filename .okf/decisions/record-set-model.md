---
type: Decision
title: Record sets in zone file format
description: The model is the record set (name + type) with values in zone file presentation format, converted per provider at the edge.
tags: [decision, api]
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Decision

Every provider is read and written as record sets with zone file values. Hetzner and deSEC use the same model natively; Cloudflare and INWX keep single records with separate priority fields, so their packages group and convert. Provider formats (no trailing dot, separate priority, unquoted TXT) live only in the provider package.[^agents]

# Consequences

* Apps use one format, the one DNS documentation and OwnMail's record pages already show.
* Replacing a set is one operation for apps even where the provider needs several requests; atomicity differs per provider and is documented ([providers](/providers/)).

[^agents]: AGENTS.md
