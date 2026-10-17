# Apocrypha.TUI — Phase 0 tooling.
# Deviation note: the plan said Taskfile; `task` is not installed on the dev box and
# `make` is, so Makefile it is (recorded in Work/02-Plan/05-Backlog.md).

GO      ?= go
BINARY  := apocrypha
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: all build install uninstall test race vet fmt fmt-check lint tidy cover clean g1

all: build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/apocrypha

# Install the binary to $(PREFIX)/bin (default ~/.local/bin — no sudo needed).
# The early "just run `apocrypha` from anywhere" path; packaged artifacts
# (AppImage/.deb/desktop entry) land in plan task 2.7 / 7.3.
PREFIX ?= $(HOME)/.local
BINDIR := $(PREFIX)/bin

install: build
	install -d "$(BINDIR)"
	install -m 0755 bin/$(BINARY) "$(BINDIR)/$(BINARY)"
	@echo "installed $(BINDIR)/$(BINARY)"
	@case ":$$PATH:" in *":$(BINDIR):"*) ;; *) printf 'note: %s is not on your PATH — add it, e.g.\n    export PATH="%s:$$PATH"\n' "$(BINDIR)" "$(BINDIR)" ;; esac

uninstall:
	rm -f "$(BINDIR)/$(BINARY)"
	@echo "removed $(BINDIR)/$(BINARY)"

# G1 gate: scripted headless walkthrough on a real Steam game.
# Env: G1_APPID (default 264710 Subnautica), G1_SKIP_LAUNCH=1 (dry pass),
# G1_DATA (isolated store root). Records docs/g1-session-*.md as it runs.
g1: build
	./scripts/g1-walkthrough.sh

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
