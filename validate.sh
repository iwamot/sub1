#!/bin/bash
set -e

# mise
eval "$(mise activate bash)"
mise fmt
mise install

# Go
go mod tidy
mise run licenses go
mise run tables go
govulncheck ./...
go fix ./...
gofmt -w .
go vet ./...
staticcheck ./...
# -count=1 keeps Go from answering out of its test cache: the tests in e2e
# build the binary, and the cache does not see that it changed.
if [[ -n "$CI" ]]; then
  go test -count=1 ./... -coverprofile=coverage.out
else
  go test -count=1 ./... -cover
fi
trap 'rm -rf dist' EXIT
goreleaser release --snapshot --clean

# Shared lint tasks
mise run gha-lint
mise run shell-lint

# Check for uncommitted changes
git diff --exit-code
