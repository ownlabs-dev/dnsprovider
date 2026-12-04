# Decisions

* [Provider API, not an own nameserver](provider-api-not-own-nameserver.md) - Why OwnMail gets a DNS provider library before any OwnDNS
* [Record sets in zone file format](record-set-model.md) - One model for every provider
* [Plan touches only the sets it is given](plan-touches-only-given-sets.md) - Never clean up other records
* [Compare by meaning](compare-by-meaning.md) - Canonical values and joined TXT, so planning settles
* [Standard library only](dependency-policy.md) - No provider SDKs
