---
type: Provider Integration
title: INWX
description: "inwx package: DomRobot JSON-RPC with sign-in per call and optional TOTP, single records with MX/SRV priority in prio, TXT unquoted."
tags: [provider, inwx]
resource: https://github.com/ownlabs-dev/dnsprovider/tree/main/inwx
status: draft
sources:
  - id: libdns
    resource: https://github.com/libdns/inwx
    title: libdns/inwx client.go and provider.go
  - id: code
    resource: /inwx/inwx.go
    title: inwx.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Wire format

* `POST https://api.domrobot.com/jsonrpc/` (test system `api.ote.domrobot.com`) with `{"method", "params"}`; answer `{code, msg, reason, resData}`, codes 1000–1999 are success.[^libdns]
* `account.login {user, pass}` sets the `domrobot` session cookie; `tfa` other than `0`/empty needs `account.unlock {tan}` with an RFC 6238 code from the configured secret. `account.logout` at the end of every call. INWX takes each code once: the Provider remembers the last 30-second step it used and waits for the next one, one unlock at a time.[^code]
* `nameserver.list {page, pagelimit}`, `nameserver.info {domain}` → `record[]` with `id` (number or string), `name` (absolute, no dot), `type`, `content`, `ttl`, `prio`.
* `nameserver.createRecord {domain, name (relative, "" for apex), type, content, ttl, prio}`, `updateRecord {id, ttl}`, `deleteRecord {id}`; IDs are sent as numbers when they are numeric. Changes run deletes first (`dnsprovider.InOrder`).
* MX: `content` host, `prio` preference. SRV: `content` "weight port target", `prio` priority. TXT: `content` the joined, unquoted text. TTL ≥ 300 s.
* Codes: 2200–2202 `ErrUnauthorized`, 2303 `ErrZoneNotFound`, 2003/2004/2005/2302/2306/2308 `ErrInvalidRecord`, 2502 `ErrRateLimited`.

# Caveats

INWX publishes no machine-readable API description; the format follows libdns/inwx. The apex name `""`, the TXT handling of long strings and the error codes are the least certain parts: see [open gaps](/process/open-gaps.md).[^libdns]

[^libdns]: libdns/inwx
[^code]: inwx.go
