# Update Log

## 2026-12-04
* **Update**: The GitHub wiki exists and holds `wiki/`, kept in step by the Wiki workflow ([contributing](/process/contributing.md)); removed from [open gaps](/process/open-gaps.md).
* **Update**: The repository is on GitHub with the rulesets for `main` and release tags ([contributing](/process/contributing.md)); removed from [open gaps](/process/open-gaps.md).
* **Update**: After an independent code review: providers that apply one by one now delete before they create ([Plan](/api/plan.md), `InOrder`), INWX waits for a fresh two-factor code ([INWX](/providers/inwx.md)), Cloudflare keeps each set in one batch, posts split-equal TXT values once and leaves proxied TTLs alone ([Cloudflare](/providers/cloudflare.md)), unquoted TXT text with spaces is refused ([record sets](/api/record-sets.md)); the suite swaps a CNAME ([conformance suite](/testing/providertest.md)).
* **Initialization**: Created the bundle with the first version of the library (not yet released), from the code, `wiki/`, AGENTS.md, the providers' API documentation (Hetzner and Cloudflare OpenAPI documents, deSEC docs, libdns/inwx for INWX) and the design conversation with the maintainer. Nothing has run against a real provider yet: see [open gaps](/process/open-gaps.md).
