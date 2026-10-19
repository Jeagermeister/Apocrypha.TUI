#!/usr/bin/env bash
# Local mirror of .gitea/workflows/ci.yaml: same gates, same order, same linter pin.
# The test floor and linter version are read from the workflow so the two cannot
# drift; if the workflow changes shape, this script fails instead of guessing.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
workflow=.gitea/workflows/ci.yaml

floor=$(grep -oE '"\$passed" -lt [0-9]+' "$workflow" | grep -oE '[0-9]+$' || true)
lint_version=$(grep -oE 'GOLANGCI_LINT_VERSION: v[0-9.]+' "$workflow" | awk '{print $2}' || true)
if [ -z "$floor" ] || [ -z "$lint_version" ]; then
	echo "ci.sh: could not read the test floor or linter pin from $workflow" >&2
	exit 1
fi

results=$(mktemp)
trap 'rm -f "$results"' EXIT

step() { printf '\n==> %s\n' "$1"; }

step "go version"
go version && go env GOOS GOARCH

step "Build"
CGO_ENABLED=0 go build -trimpath ./...

step "Vet"
go vet ./...

step "gofmt check"
out=$(gofmt -l .)
if [ -n "$out" ]; then
	echo "gofmt needed for:"; echo "$out"; exit 1
fi

step "Test"
if ! go test -count=1 -json ./... >"$results"; then
	echo "tests failed:"
	if command -v jq >/dev/null 2>&1; then
		jq -r 'select(.Action=="fail" and .Test!=null) | "  \(.Package) \(.Test)"' "$results"
	else
		grep '"Action":"fail"' "$results" | grep '"Test":' || true
	fi
	echo "rerun one with: go test ./<pkg> -run <Test> -count=1 -v"
	exit 1
fi

step "Verify tests actually ran"
passed=$(grep '"Test":' "$results" | grep -c '"Action":"pass"' || true)
echo "individual tests passed: $passed (floor $floor)"
if [ "$passed" -lt "$floor" ]; then
	echo "Only $passed individual tests passed (expected at least $floor) - packages may have silently stopped running"
	exit 1
fi

step "Race detector"
go test -count=1 -race ./...

step "golangci-lint $lint_version"
lint=golangci-lint
if ! command -v "$lint" >/dev/null 2>&1 || [ "v$("$lint" version --short 2>/dev/null)" != "$lint_version" ]; then
	gobin="${XDG_CACHE_HOME:-$HOME/.cache}/apocrypha-ci/golangci-lint-$lint_version"
	lint="$gobin/golangci-lint"
	if [ ! -x "$lint" ]; then
		echo "installing golangci-lint $lint_version into $gobin"
		GOBIN="$gobin" go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$lint_version"
	fi
fi
"$lint" run --timeout 5m ./...

printf '\nci: all gates passed\n'
