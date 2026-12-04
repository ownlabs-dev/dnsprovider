---
type: Decision
title: Plan touches only the sets it is given
description: Plan never changes or deletes a record set that is not in desired; deletion is explicit (a desired set without values).
tags: [decision, safety]
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Decision

Zones hold records of other apps and people (web, verification records, other mail). `Plan` only looks at the sets it is given; there is no "make the zone exactly this" mode. To remove a set, list it without values.[^agents]

# Consequences

* The conformance suite checks that sets outside its test label are unchanged.
* SECURITY.md lists changes to unrequested records as in scope.

[^agents]: AGENTS.md
