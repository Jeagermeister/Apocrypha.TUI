# Apocrypha.TUI — Phase 0 tooling.
# Deviation note: the plan said Taskfile; `task` is not installed on the dev box and
# `make` is, so Makefile it is (recorded in Work/02-Plan/05-Backlog.md).

GO      ?= go
BINARY  := apocrypha-tui
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: all build test race vet fmt fmt-check lint tidy cover clean

all: build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/apocrypha-tui

test:
	$(GO) test -count=1 ./...

race:
	$(GO) test -count=1 -race ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

lint:
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run || echo "golangci-lint not installed; run 'go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest'"

tidy:
	$(GO) mod tidy

cover:
	$(GO) test -count=1 -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

clean:
	rm -rf bin coverage.out test-results.json
