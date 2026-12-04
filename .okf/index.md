---
okf_version: "0.2"
---

# dnsprovider knowledge bundle

Knowledge about dnsprovider (`github.com/ownlabs-dev/dnsprovider`): a Go library that reads and changes DNS records at the provider hosting a zone (Hetzner, Cloudflare, deSEC, INWX) behind one `dnsprovider.Provider` interface, with `Plan` to compute changes from a desired state. Built from the code, `wiki/`, AGENTS.md, the providers' API documentation and the design conversation that started it (as of the first version, before any release).

* [Overview](overview.md) - What dnsprovider is, what it is not, and how the repository is laid out

# Sections

* [API](api/) - The Provider interface, record sets and values, Plan, names, errors
* [Providers](providers/) - Hetzner, Cloudflare, deSEC, INWX and memory: credentials, wire format, limits
* [Testing](testing/) - The providertest conformance suite, the API fakes, the commands
* [Decisions](decisions/) - Durable "why we do it this way" decisions
* [Process](process/) - Git, pull requests, releases, docs, and what is still open
