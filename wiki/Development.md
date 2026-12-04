# Development

```sh
make test   # vet and tests with the race detector
make fuzz   # the value parser (FUZZTIME=5m for longer)
make lint   # shellcheck, script tests, actionlint
make okf    # validate the knowledge bundle in .okf/ (needs uv)
```

The repository carries a knowledge bundle in `.okf/` (Open Knowledge Format) for people and agents: API, providers, decisions and open gaps. Change it in the same pull request as the code it describes.

## Fakes and the conformance suite

Every provider package has a `fake_test.go`: an HTTP server that imitates the provider's API as its documentation describes it (the comment names the source). `TestConformance` runs `providertest.Run` against it: create sets of every type, read them back, change values and TTLs, delete, check that planning again finds nothing and that other sets stayed the same.

The fakes are only as good as our reading of the documentation. When a live run shows a difference, fix the fake first, so the test catches it, then the provider.

## Live tests

`live_test.go` in each provider package runs the same suite against the real API. It needs credentials and a zone in environment variables (see the file) and writes only below one made-up name (`dnsprovider-test-1a2b3c`), deleting it again at the end. Use a zone that is not in production anyway.

```sh
DNSPROVIDER_LIVE_DESEC_TOKEN=… DNSPROVIDER_LIVE_DESEC_ZONE=test.example.com \
  go test -tags live -run Live -v ./desec/
```

## Releases

By hand from `main` with the Release workflow (`gh workflow run release.yml --ref main`), which computes the version from the Conventional Commits since the last tag.
