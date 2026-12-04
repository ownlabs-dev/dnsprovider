# Getting started

```sh
go get github.com/ownlabs-dev/dnsprovider@latest
```

## Connect a provider

```go
import "github.com/ownlabs-dev/dnsprovider/hetzner"

p, err := hetzner.New(hetzner.Config{Token: os.Getenv("HETZNER_TOKEN")})
```

`New` does not contact the provider. Wrong credentials show in the first request as `dnsprovider.ErrUnauthorized`. To check credentials when a user enters them, call `p.Zones(ctx)`: it lists the zones the credentials can change.

## Plan, show, apply

```go
desired := []dnsprovider.RecordSet{
	{Name: "@", Type: "MX", TTL: time.Hour, Values: []string{"10 mail"}},
	{Name: "@", Type: "TXT", Values: []string{dnsprovider.QuoteTXT("v=spf1 mx -all")}},
	{Name: "mail._domainkey", Type: "TXT", Values: []string{dnsprovider.QuoteTXT(dkimRecord)}},
	{Name: "old", Type: "A"}, // no values: delete this set if it exists
}

current, err := p.RecordSets(ctx, "example.com")
changes, err := dnsprovider.Plan("example.com", current, desired)
for _, c := range changes {
	fmt.Println(c.Kind(), c.Old, c.New) // show them to the user
}
err = p.Apply(ctx, "example.com", changes)
```

`Plan` only looks at the sets in `desired`. Every other record in the zone stays as it is. Planning again after `Apply` returns no changes. `dnsprovider.Sync` does all three steps at once when there is nothing to show.

When `Apply` fails part way (providers that send one request per change, see [[Providers|Providers]]), read the zone and plan again: the changes that remain are what is left to do.

## Errors

Check errors with `errors.Is`:

| Error | Meaning |
|---|---|
| `ErrZoneNotFound` | The zone does not exist at the provider, or the credentials cannot see it |
| `ErrUnauthorized` | Credentials wrong, expired, or without the rights (for INWX: two-factor secret missing) |
| `ErrInvalidRecord` | A name, value or TTL is not valid, here or at the provider |
| `ErrUnsupportedType` | The type cannot be written (see [[Record Sets and Values|Record-Sets-and-Values]]) |
| `ErrRateLimited` | The provider still refused after waiting and retrying |

Provider errors are `*dnsprovider.APIError` values with the provider's status, code and message, for showing to the user. They never contain credentials.

## Tests in your app

`memory.New("example.com")` is a provider in memory that behaves like the others: use it in your app's tests. `providertest.Run` is the suite every provider passes.
