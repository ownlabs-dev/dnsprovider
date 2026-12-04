# Contributing to dnsprovider

Thanks for helping. dnsprovider is small on purpose, so a short heads-up before larger work (a new provider, a new method) saves everyone time.

## Before you start

- **Bugs and concrete features:** [issues](https://github.com/ownlabs-dev/dnsprovider/issues/new/choose). For anything bigger than a small fix, comment on the issue (or open one) first, so we can agree on the approach.
- **Security problems:** never in public, see [SECURITY.md](SECURITY.md).

## Setting up

You need Go (the version in `go.mod`), and shellcheck for `make lint`. The tests need no network and no accounts: every provider runs against a fake of its API.

```sh
make test
make fuzz
make lint
```

## Making a change

1. Fork, then branch from `main`.
2. Read [AGENTS.md](AGENTS.md): the rules that are easy to break (every guarantee is in the conformance suite, Plan never touches other sets, values are canonical at the boundary, no credentials in errors, no dependencies).
3. Add tests with the change, and update the documentation in `wiki/` (and the README and package docs, where they cover the same thing) and the knowledge bundle in `.okf/` (then `make okf`) in the same pull request.
4. Run `make test` and `make lint`, and `make fuzz` for changes to the value parser. For changes to a provider, run its live test against a real zone you own (`go test -tags live -run Live ./<provider>/`, see the provider's `live_test.go`) and say in the pull request that you did.

## A new provider

A package with `New(Config)`, a `Config` that hides its secrets from `%v`, the three methods of `dnsprovider.Provider`, a `fake_test.go` that imitates the provider's API as its documentation describes it (name the source in a comment), `TestConformance` against the fake and `TestLive` behind `-tags live`. Add it to the README, the wiki's Providers page and the issue template.

## Pull requests

- The title follows [Conventional Commits](https://www.conventionalcommits.org): `feat: …`, `fix: …`, `docs: …`, `chore: …`, with an optional scope like `fix(cloudflare): …`. The same applies to every commit. The `commits` check enforces it, and release versions are computed from it.
- Reference the issue (`Closes #12`) and fill in the template.
- Pull requests are merged with a merge commit, so keep the commits readable.

## License

dnsprovider is licensed under the [Apache License 2.0](LICENSE). By contributing, you agree that your contribution is licensed under the same terms, and that you have the right to contribute it.

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).
