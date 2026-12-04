# Security policy

dnsprovider changes DNS records with credentials that can redirect a domain's mail and web traffic, so security reports are welcome and taken seriously.

## Reporting a vulnerability

**Please do not open a public issue.** Report it privately instead:

1. Go to [Security → Report a vulnerability](https://github.com/ownlabs-dev/dnsprovider/security/advisories/new).
2. Describe what is affected, how to reproduce it (ideally a Go test), and what an attacker gains. Add the version from your `go.mod` and the provider. Never include real credentials.

You get an answer within a week. Once a fix is released, the advisory is published, and you are credited unless you prefer not to be.

## Supported versions

dnsprovider is before 1.0. Fixes go into `main` and into the next release, which is cut promptly for security fixes. Only the **latest release** receives fixes.

## Scope

In scope: the packages in this repository, for example credentials leaking into errors, logs or URLs, changes to records the caller did not ask for (Plan or Apply touching other sets), values that are written differently than they were checked, or crashes and unbounded memory use caused by a malicious or broken API answer.

Out of scope: vulnerabilities in Go (report them upstream), the DNS providers and their APIs, attackers who control the app's process or its configuration, and how an app stores the credentials it passes in.
