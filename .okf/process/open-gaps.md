---
type: Status Report
title: Open gaps
description: "What dnsprovider has not verified or built yet: no live run against any real provider, INWX format inferred, no repository or release, not yet used in OwnMail."
tags: [status, testing]
status: draft
stale_after: 2027-03-01
sources:
  - id: code
    resource: /
    title: The repository as of 2026-12-04
  - id: conversation
    resource: "design conversation with the maintainer, 2026-12-04; not published"
    title: Design conversation
    author: human:danielgtmn
    last_modified: 2026-12-04
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T10:30:00Z }
---

# Open

* **No live run against any real provider.** All providers pass the suite only against fakes built from documentation. Needs a test zone and credentials per provider.[^code]
* **INWX** follows libdns/inwx, not a published spec: apex name `""` on create, how long TXT values are stored, the error codes, whether `updateRecord` accepts only `id` and `ttl`, and that a two-factor code is refused when reused (taken from lego's INWX provider) are unconfirmed.
* **Hetzner:** whether values come back with relative names (handled as relative to the zone) and how TXT strings over 255 bytes are returned is unconfirmed.
* **Cloudflare:** the zone ID cache is never cleared (a deleted and re-created zone needs a new Provider); changes over 200 operations are several transactions; the batch size limit per plan is assumed; that a proxied record's TTL cannot be patched follows Cloudflare's docs, not a test.
* **Repository:** on GitHub (`ownlabs-dev/dnsprovider`) without a release; branch protection with the required checks `go`, `lint`, `commits` is not set up yet, and the wiki workflow needs the wiki created once.
* **OwnMail** does not use it yet; the opt-in "set records myself" flow is not designed.[^conversation]
* **Fuzzing** locally showed throughput dropping to 0 execs/s after a few seconds without a failure; a 3-million-input random stress run found no hang. Worth watching in CI.

[^code]: The repository as of 2026-12-04
[^conversation]: Design conversation
