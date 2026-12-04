.PHONY: test fuzz lint okf

# go vet and the tests with the race detector. The providers run the
# conformance suite against fakes of their APIs; nothing goes to the
# network. Live tests: go test -tags live -run Live ./<provider>/
test:
	go vet ./... && go test -race ./...

# The value parser's fuzz target for a while (FUZZTIME=5m for longer).
FUZZTIME ?= 1m
fuzz:
	go test -run '^$$' -fuzz '^FuzzCanonical$$' -fuzztime $(FUZZTIME) ./internal/rdata

lint:
	shellcheck scripts/*.sh && scripts/commit-type_test.sh && go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12

# The knowledge bundle in .okf/ against the OKF v0.2 rules (needs uv; the
# vendored validate skill fetches PyYAML).
okf:
	uv run .claude/skills/validate/scripts/okf_validate.py .okf --strict
