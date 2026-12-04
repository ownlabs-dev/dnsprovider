---
type: Provider Integration
title: deSEC
description: "desec package: record sets in zone file format, all changes in one atomic bulk PATCH, cursor paging via Link headers."
tags: [provider, desec]
resource: https://github.com/ownlabs-dev/dnsprovider/tree/main/desec
status: draft
sources:
  - id: docs
    resource: https://desec.readthedocs.io/en/latest/dns/rrsets.html
    title: deSEC docs, Retrieving and Manipulating DNS Information
    author: org:desec
    last_modified: 2026-12-04
  - id: code
    resource: /desec/desec.go
    title: desec.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Wire format

* Base `https://desec.io/api/v1`, `Authorization: Token <token>`.[^docs]
* `GET /domains/`, `GET /domains/{name}/rrsets/` with `?cursor=` and the `Link: …; rel="next"` header (500 items per page).
* All changes in one `PATCH /domains/{name}/rrsets/` with `[{subname, type, ttl, records}]`; `subname: ""` for the apex (`@` is not accepted in bodies); `records: []` deletes. deSEC applies all or nothing.[^docs]
* Values in zone file format; hostnames need a trailing dot, TXT quoted.
* TTL from the domain's `minimum_ttl` (usually 3600) to 86400. New sets without TTL get `minimum_ttl` from `GET /domains/{name}/`.[^code]
* Errors: `{"detail": …}` or, for bulk, a list with one object of field errors per set; flattened into one message.

[^docs]: deSEC docs
[^code]: desec.go
