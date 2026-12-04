---
type: Decision
title: Standard library only
description: dnsprovider depends on the Go standard library only; provider clients, paging and TOTP are hand-written.
tags: [decision, dependencies, security]
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
  - id: ci
    resource: /.github/workflows/ci.yml
    title: CI workflow
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Decision

No dependencies, no provider SDKs; CI fails if `go.mod` requires anything. The clients are small: JSON over HTTP via `internal/httpx`, TOTP (RFC 6238) for INWX in a few lines, pinned by the RFC's test vectors. Apache-2.0: no GPL/AGPL code, so nothing is copied from OwnMail.[^agents][^ci]

[^agents]: AGENTS.md
[^ci]: CI workflow
