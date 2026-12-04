---
type: Error Model
title: Errors
description: "ErrZoneNotFound, ErrUnauthorized, ErrInvalidRecord, ErrUnsupportedType, ErrRateLimited, wrapped in *APIError with the provider's message."
tags: [api, errors, security]
resource: https://github.com/ownlabs-dev/dnsprovider/blob/main/dnsprovider.go
status: draft
sources:
  - id: code
    resource: /dnsprovider.go
    title: dnsprovider.go
  - id: httpx
    resource: /internal/httpx/httpx.go
    title: internal/httpx
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Schema

| Error | When |
|---|---|
| `ErrZoneNotFound` | zone missing or not visible to the credentials |
| `ErrUnauthorized` | credentials wrong, expired, lacking rights; INWX two-factor secret missing |
| `ErrInvalidRecord` | invalid name, value or TTL, here or at the provider |
| `ErrUnsupportedType` | type cannot be written |
| `ErrRateLimited` | still refused after the retries |

Provider errors are `*APIError{Provider, Status, Code, Message, Err}`; `Unwrap` returns `Err`, one of the above or nil.[^code]

# Rules

* Errors never contain credentials: tokens travel in headers, INWX passwords in the body, never in URLs; Config types redact secrets from `%v`, `%+v`, `%#v`.
* `httpx` retries 429 for every method (honouring Retry-After), server and network errors only for GET, PUT and DELETE; four attempts, at most 30 s between them. Answers over 32 MiB are an error.[^httpx]

[^code]: dnsprovider.go
[^httpx]: internal/httpx
