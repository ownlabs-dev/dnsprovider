# Security

DNS credentials can redirect a domain's mail and web traffic. dnsprovider treats them accordingly.

## Credentials

- Credentials travel in request headers (tokens) or request bodies (INWX sign-in), never in URLs.
- Errors contain the provider's message, status and code, never credentials.
- The `Config` types print `[redacted]` instead of secrets with `%v`, `%+v` and `%#v`, so they can be logged.
- Storing the credentials is up to the app: encrypt them at rest (for example with panzerschrank).
- Use the narrowest credentials the provider offers: a Cloudflare token limited to DNS of the zones, an INWX sub-account limited to the nameserver functions.

## What Plan and Apply never do

- `Plan` never changes or deletes a set it was not given. Zones hold records of other apps and people.
- `Apply` checks every change before the first request (`CheckChanges`): valid names and values, no set twice, the provider's TTL limits.

## Untrusted answers

- Answers are read up to 32 MiB; larger answers are an error.
- Values from the provider are parsed by the same parser as the app's values; it is fuzzed.
- Retries are bounded (four attempts, at most 30 s between them) and stop when the context ends.
