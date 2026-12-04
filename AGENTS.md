# AGENTS.md

Guidance for AI coding agents (and people) working on dnsprovider. User
documentation lives in [`wiki/`](wiki/) and is copied to the GitHub wiki by
a workflow: edit it there. The package docs are shown on pkg.go.dev.

## What this is

dnsprovider reads and changes DNS records at the provider that hosts a
zone, behind one interface (`dnsprovider.Provider`: Zones, RecordSets,
Apply), with `Plan` to compute the changes from a desired state. Its first
user is OwnMail, to set a domain's mail records itself (opt-in) instead of
only showing them. It changes records in existing zones, nothing more.

## Layout

```
dnsprovider.go         Provider, RecordSet, Change, the errors, APIError
plan.go                Canonical, Plan, CheckChanges, Sync, SortRecordSets
name.go                Zone, Absolute, Relative and the name rules
values.go              QuoteTXT, TXTStrings
internal/rdata/        the value parser: zone file values per type, canonical
                       form, comparison keys (TXT joined), splitters for providers
internal/httpx/        the JSON-over-HTTP client: retries, size limits, errors
hetzner/ cloudflare/   one package per provider, each with fake_test.go (a fake
desec/ inwx/           of the provider's API) and live_test.go (-tags live)
memory/                in-memory provider for app tests, the reference
providertest/          the conformance suite every provider passes
wiki/                  documentation (synced to the GitHub wiki)
.okf/                  knowledge bundle (Open Knowledge Format): API, providers,
                       decisions, open gaps, for people and agents
.claude/skills/        the OKF skills (okf, validate, visualize), vendored unchanged
scripts/               commit-type.sh (Conventional Commits check) and its test
```

## Rules that are easy to break

- **Every guarantee is in `providertest`, and every provider passes it**,
  against its fake in `make test` and against the real API with
  `-tags live`. A new guarantee gets a test there, not in one provider.
- **The fakes follow the providers' documentation, not our code.** Each
  fake's comment names its source (OpenAPI document, docs, reference
  client). When a live run shows the real API differs, fix the fake first,
  then the provider.
- **Plan never touches a set it was not given.** No "clean up" of other
  records, ever: zones hold records of other apps and people.
- **Values are canonical at the boundary.** Providers return canonical
  sets (`dnsprovider.Canonical`, or raw values for types the parser does
  not know) and receive canonical sets in Apply (`CheckChanges`). Provider
  formats (no trailing dot, separate priority, unquoted TXT) live only in
  the provider package.
- **Compare with `rdata.CompareKey`, not string equality**, or providers
  that split TXT differently show a change forever.
- **No credentials in errors, logs or `%v`.** Config types redact secrets
  in `String()`/`GoString()`; credentials travel in headers or request
  bodies, never in URLs; errors quote the provider's message only.
- **Dependencies: the standard library only.** CI fails on anything
  else. No provider SDKs; ask before adding a dependency.
- **Untrusted input has limits.** Answers are read with `httpx.MaxBody`;
  the value parser is fuzzed.
- **Out of scope:** creating zones, registrars, DNSSEC keys, Cloudflare
  proxy settings, waiting for DNS propagation.
- Pin GitHub Actions to commit SHAs with a version comment. Apache-2.0: no
  GPL/AGPL code (do not copy from AGPL projects such as OwnMail).

## Commands

```sh
make test            # go vet + go test -race (fake APIs, no network)
make fuzz            # the value parser for a minute (FUZZTIME=5m)
make lint            # shellcheck, script tests, actionlint
make okf             # validate the knowledge bundle (needs uv)
go test -tags live -run Live ./hetzner/   # real API, DNSPROVIDER_LIVE_* env (see live_test.go)
```

## Done means tested

Every change comes with tests. A change to a provider runs the conformance
suite against its fake, and against the real API (`-tags live`) before it
is called done; if that was not possible, say so explicitly. For changes
to the API, use the new version in OwnMail (with a `replace` directive).

## Git, pull requests, releases

- `main` is protected: pull requests only, merged with a **merge commit**.
  Required checks: `go`, `lint`, `commits`. CI skips jobs whose files did
  not change.
- **Conventional Commits** for every commit on `main` and every PR title
  (`feat:`, `fix:`, `perf:`, `docs:`, `chore:`, `ci:`, `refactor:`,
  `test:`, `build:`, optional scope and `!`). The `commits` check enforces it.
- Update the wiki (and README where it covers the same) in the same PR as
  the behaviour it describes.
- Keep `.okf/` in step the same way: when a change affects a concept there,
  update it (and its `generated`) and `log.md` in the same PR, then check
  the bundle with `make okf`. The bundle is public: cite code, wiki,
  commits, issues or the providers' docs, nothing internal. Use the
  vendored skills (`/okf`, `/validate`, `/visualize`) to work on it.
- **Releases are made by hand from `main`:** run the Release workflow
  (`gh workflow run release.yml --ref main`). It tags the next version
  computed from the commits (`fix:` patch, `feat:` minor, `!` major) and
  publishes a GitHub release. Apps then `go get github.com/ownlabs-dev/dnsprovider@vX.Y.Z`.
  A pushed version is permanent (the Go module proxy keeps it), so release
  on purpose, not on every merge.
