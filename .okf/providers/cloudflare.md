---
type: Provider Integration
title: Cloudflare
description: "cloudflare package: single records grouped into sets, MX/SRV/CAA/TLSA converted, changes sent as one dns_records/batch transaction."
tags: [provider, cloudflare]
resource: https://github.com/ownlabs-dev/dnsprovider/tree/main/cloudflare
status: draft
sources:
  - id: spec
    resource: https://github.com/cloudflare/api-schemas/blob/main/openapi.json
    title: Cloudflare API OpenAPI document
    author: org:cloudflare
    last_modified: 2026-12-04
  - id: code
    resource: /cloudflare/cloudflare.go
    title: cloudflare.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Wire format

* Base `https://api.cloudflare.com/client/v4`, `Authorization: Bearer <token>` (Zone:Read, DNS:Edit). Envelope `{success, errors:[{code,message}], result, result_info.total_pages}`.[^spec]
* Zone ID from `GET /zones?name=…`, cached per Provider. Records `GET /zones/{id}/dns_records?per_page=5000&page=n`.
* Names absolute without trailing dot. MX: `content` host + `priority`. SRV, CAA, TLSA written with `data` objects and read from `data` (fallback `content`). TXT `content` is quoted strings (RFC 1035), as the schema requires. TTL 1 = automatic (read as 0).[^spec]
* Changes: `POST /zones/{id}/dns_records/batch {deletes:[{id}], patches:[{id, ttl}], posts:[…]}`, executed by Cloudflare in one database transaction, deletes first. Over 200 operations, sets are packed into several batches without splitting a set (only a single set with more than 200 operations is split).[^code]

# Behaviour

Per-record diff inside a set: records whose value stays are kept (proxy setting, comment, tags survive) and only patched if the TTL changes; removed values are deleted, new ones posted as DNS only (`proxied: false` for A, AAAA, CNAME). A value given twice in different TXT splits is posted once. Proxied records always have the automatic TTL; their TTL is never patched, so sets with proxied records should be planned with TTL 0. Error codes 10000 and 9109 are `ErrUnauthorized`.

[^spec]: Cloudflare API OpenAPI document
[^code]: cloudflare.go
