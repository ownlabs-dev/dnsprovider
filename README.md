<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dnsprovider-logo-light.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/dnsprovider-logo-dark.svg">
  <img src="docs/images/dnsprovider-logo-dark.svg" alt="dnsprovider" height="56">
</picture>

# dnsprovider

Read and change DNS records at the provider that hosts your zone, from Go,
behind one small interface: Hetzner, Cloudflare, deSEC and INWX. Describe
the records your app needs, see what would change, then apply it.

```go
p, _ := hetzner.New(hetzner.Config{Token: token}) // or cloudflare.New, desec.New, inwx.New

desired := []dnsprovider.RecordSet{
	{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 mail"}},
	{Name: "@", Type: "TXT", Values: []string{dnsprovider.QuoteTXT("v=spf1 mx -all")}},
	{Name: "_dmarc", Type: "TXT", Values: []string{`"v=DMARC1; p=quarantine"`}},
}

current, _ := p.RecordSets(ctx, "example.com")
changes, _ := dnsprovider.Plan("example.com", current, desired)
for _, c := range changes {
	fmt.Println(c) // create @ MX (TTL 3600): 10 mail.example.com. …
}
err := p.Apply(ctx, "example.com", changes)
```

## What you get

- **One model for every provider.** Record sets (all records of one name
  and type) with values in zone file format: `10 mail.example.com.`,
  `"v=spf1 mx -all"`. MX priorities, SRV, CAA and TLSA parts, TXT quoting
  and splitting are converted to and from each provider's own format.
- **See before you change.** `Plan` compares what the zone should have
  with what it has and returns the changes, to show them first. It only
  touches the sets you name: everything else in the zone stays.
- **Compared by meaning.** `2001:0db8::0001` equals `2001:db8::1`, names
  are compared without case, a long DKIM key split differently by the
  provider is still the same key. Planning again after applying finds
  nothing to do.
- **Checked before sending.** Values are parsed per type; a CNAME next to
  other records, a second CNAME, or a TTL the provider does not take are
  refused before any request.
- **Errors you can check:** `ErrZoneNotFound`, `ErrUnauthorized`,
  `ErrInvalidRecord`, `ErrUnsupportedType`, `ErrRateLimited` with
  `errors.Is`, and the provider's own message. Credentials never show up in
  errors or logs; config types hide them from `%v`.
- **No dependencies:** the standard library only. Rate limits are waited
  out, answers are size-limited.

## Providers

| Package | Provider | Credentials | Apply |
|---|---|---|---|
| `hetzner` | Hetzner (Cloud API zones) | API token of the Cloud project | one request per change |
| `cloudflare` | Cloudflare | API token with Zone:Read, DNS:Edit | one batch (one transaction) |
| `desec` | deSEC | API token | one request, all or nothing |
| `inwx` | INWX | user name, password, optional two-factor secret | one request per record |
| `memory` | in memory, for tests | none | all or nothing |

Record types: A, AAAA, CNAME, MX, TXT, SRV, CAA, TLSA, NS, PTR. Other
types are read (with their values as the provider gives them) but not
written.

## Not included

Creating zones, registering domains, DNSSEC keys, and Cloudflare's proxy
settings. dnsprovider changes records in zones that exist.

## Install

```sh
go get github.com/ownlabs-dev/dnsprovider@latest
```

## Documentation

The [wiki](https://github.com/ownlabs-dev/dnsprovider/wiki): getting
started, record sets and values, providers, security. The API with
examples is on [pkg.go.dev](https://pkg.go.dev/github.com/ownlabs-dev/dnsprovider).

## Development

```sh
make test   # vet and tests with the race detector (fake APIs, no network)
make fuzz   # fuzz the value parser (FUZZTIME=5m)
make lint   # shellcheck, script tests, actionlint
go test -tags live -run Live ./hetzner/   # against the real API, DNSPROVIDER_LIVE_* env
```

See [AGENTS.md](AGENTS.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache-2.0](LICENSE).
