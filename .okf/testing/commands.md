---
type: Runbook
title: Test commands
description: "make test, make fuzz, make lint, and the live tests behind -tags live with DNSPROVIDER_LIVE_* variables."
tags: [testing, runbook]
status: draft
sources:
  - id: makefile
    resource: /Makefile
    title: Makefile
  - id: ci
    resource: /.github/workflows/ci.yml
    title: CI workflow
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Commands

```sh
make test   # go vet + go test -race; providers against their fakes, no network
make fuzz   # FuzzCanonical in internal/rdata (FUZZTIME=5m)
make lint   # shellcheck, scripts/commit-type_test.sh, actionlint
make okf    # validate this bundle (uv, vendored validate skill)
go test -tags live -run Live -v ./desec/   # real API
```

Live variables: `DNSPROVIDER_LIVE_<PROVIDER>_TOKEN` and `…_ZONE` for hetzner, cloudflare, desec; for inwx `…_INWX_USER`, `…_INWX_PASSWORD`, `…_INWX_ZONE`, optional `…_INWX_TOTP` and `…_INWX_ENDPOINT` (test system). Without them the live test skips.[^makefile]

CI (`go` job) checks gofmt, vet, `go mod tidy -diff`, `make test`, 30 s of fuzzing and that `go.mod` has no requirements.[^ci]

[^makefile]: Makefile
[^ci]: CI workflow
