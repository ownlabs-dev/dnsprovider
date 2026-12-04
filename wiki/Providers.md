# Providers

| Package | Credentials | TTL | Apply |
|---|---|---|---|
| `hetzner` | API token of the Hetzner Cloud project | ≥ 60 s | one request per change, waits for each |
| `cloudflare` | API token with Zone:Read and DNS:Edit | 60 s to 1 day, or 0 (automatic) | one batch request (one transaction); over 200 operations several, each set in one |
| `desec` | API token | domain's minimum (usually 1 h) to 1 day | one request, all or nothing |
| `inwx` | user name, password, two-factor secret if set | ≥ 300 s | one request per record |
| `memory` | none | any | all or nothing |

All providers wait and retry when the API answers 429 Too Many Requests (honouring Retry-After), and retry reads after server errors.

## Hetzner

The DNS zones of the Hetzner Cloud API (`api.hetzner.cloud/v1/zones`), not the older DNS Console API (`dns.hetzner.com`). Create the token in the Cloud project that holds the zones (Security → API tokens, read and write). Only zones in primary mode are listed and changed.

Changes are actions that Hetzner carries out in the background; the provider waits for each before the next, deleting before it creates so that a CNAME can be replaced by other records. Comments on records are lost when a set's values change. Values are stored in zone file format; names in existing values without a trailing dot are read as relative to the zone.

## Cloudflare

Create a token under My Profile → API Tokens with Zone → Zone → Read and Zone → DNS → Edit, for the zones it should change.

Cloudflare keeps single records with MX priority and the parts of SRV, CAA and TLSA records in separate fields; the provider converts them. Records the provider creates are "DNS only" (not proxied). A record whose value stays the same keeps its proxy setting, comment and tags; when a set changes, only the records whose values change are deleted or added. TTL 0 is Cloudflare's "automatic" and reads back as 0. Proxied records always have the automatic TTL: give their sets TTL 0, otherwise Plan keeps proposing a TTL change that the provider skips.

## deSEC

Create a token at desec.io under Token Management. Restrictions set on the token (allowed IP addresses, scopes) apply to the provider too.

All changes go in one bulk request that deSEC applies completely or not at all. New sets without a TTL get the domain's minimum TTL.

## INWX

The DomRobot JSON-RPC API with the account's user name and password. A sub-account limited to the nameserver functions is enough and recommended. If the account has two-factor sign-in, set `TOTPSecret` to the secret shown when it was set up (the base32 text behind the QR code); the provider computes the codes. `inwx.TestEndpoint` is INWX's test system, with its own accounts.

Every call signs in and out again. INWX takes each two-factor code once, so a second sign-in within the same 30 seconds (for example `Sync`, which reads and then applies) waits for the next code. New records without a TTL get 3600 seconds; deletes go before creates.

INWX publishes no machine-readable description of its API; the provider follows the documented methods and `github.com/libdns/inwx`. Run the live test before relying on it.

## Memory

`memory.New(zones...)` keeps zones in memory and behaves like the real providers, for tests of apps.
