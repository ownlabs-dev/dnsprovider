# dnsprovider

dnsprovider reads and changes DNS records at the provider that hosts a zone (Hetzner, Cloudflare, deSEC, INWX), from Go, behind one small interface. An app describes the record sets it needs, `Plan` shows what would change, `Apply` makes the change.

- [[Getting Started|Getting-Started]]: install, the first plan and apply, errors.
- [[Record Sets and Values|Record-Sets-and-Values]]: names, values in zone file format, how sets are compared.
- [[Providers|Providers]]: credentials, limits and behaviour of each provider.
- [[Security|Security]]: credentials, what Plan never does, untrusted answers.
- [[Development|Development]]: tests, fakes, live tests, releases.

The API with examples is on [pkg.go.dev](https://pkg.go.dev/github.com/ownlabs-dev/dnsprovider).
