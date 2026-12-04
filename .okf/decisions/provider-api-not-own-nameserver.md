---
type: Decision
title: Provider API, not an own nameserver
description: OwnMail should set DNS records through the zone's existing provider; an own authoritative nameserver (OwnDNS) is deferred, at most as a hidden primary.
tags: [decision, ownmail, owndns, naming]
sources:
  - id: conversation
    resource: "design conversation with the maintainer, 2026-12-04; not published"
    title: Design conversation (OwnMail DNS, OwnDNS, naming)
    author: human:danielgtmn
    last_modified: 2026-12-04
  - id: ownmail-readme
    resource: https://github.com/ownlabs-dev/ownmail#why-ownmail
    title: OwnMail README ("OwnMail never changes your DNS itself")
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T09:00:00Z }
---

# Context

DNS is the biggest hurdle when setting up OwnMail: it lists and checks every record but never changes DNS itself.[^ownmail-readme] An own nameserver (OwnDNS) was considered.[^conversation]

# Decision

First a library that writes records at the provider that already hosts the zone (Hetzner, Cloudflare, deSEC, INWX), opt-in in OwnMail with the changes shown before they are made. An own nameserver is deferred: a single public nameserver on the mail server is a single point of failure, registries such as DENIC expect at least two, DNSSEC rollovers are risky, and open port 53 attracts reflection abuse. If OwnDNS comes, then as a hidden primary with public secondaries.[^conversation]

The maintainer chose a plain technical name, `dnsprovider`, over the German-word names of the sibling libraries, since it is only a library.[^conversation]

[^conversation]: Design conversation with the maintainer
[^ownmail-readme]: OwnMail README
