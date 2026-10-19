# Apocrypha.TUI — Phase 0 tooling.
# Deviation note: the plan said Taskfile; `task` is not installed on the dev box and
# `make` is, so Makefile it is (recorded in Work/02-Plan/05-Backlog.md).

GO      ?= go
BINARY  := apocrypha
PREFIX  ?= $(HOME)/.local
# Untracked files count as dirty too: `git describe --dirty` only sees
# tracked modifications, which made a run with an untracked artifact stamp a
# clean-looking version (P2-22).
VERSION ?= $(shell v=$$(git describe --tags --always 2>/dev/null); \
	if [ -z "$$v" ]; then echo dev; \
	elif [ -n "$$(git status --porcelain 2>/dev/null)" ]; then echo "$$v-dirty"; \
	else echo "$$v"; fi)
# sourceDir/installPrefix are embedded so `apocrypha update` can update a
# dev-built install from its own checkout. Release builds (7.5) use the
# release-download self-updater instead.
LDFLAGS := -X main.version=$(VERSION) \
	-X 'main.sourceDir=$(CURDIR)' \
	-X 'main.installPrefix=$(PREFIX)'

.PHONY: all build install uninstall update test race vet fmt fmt-check lint ci hooks tidy cover clean g1 release-check snapshot release

all: build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/apocrypha

# Install the binary + launcher + freedesktop icon/desktop entry under
# $(PREFIX) (default ~/.local — no sudo needed). The hicolor tree + .desktop
# make it appear in GNOME/KDE/XFCE launchers and docks; packaged AppImage/.deb
# artifacts land in plan task 2.7 / 7.3.
BINDIR := $(PREFIX)/bin
APPDIR := $(PREFIX)/share/applications
ICONDIR := $(PREFIX)/share/icons/hicolor
ICON_SIZES := 16 22 24 32 48 64 128 256 512
ICON_SIZES_2X := 22 24 32 48 64

install: build
	install -d "$(BINDIR)"
	install -m 0755 bin/$(BINARY) "$(BINDIR)/$(BINARY)"
	install -m 0755 scripts/apocrypha-launch.sh "$(BINDIR)/apocrypha-launch"
	@for s in $(ICON_SIZES); do \
		install -Dm0644 "assets/icons/hicolor/$${s}x$${s}/apps/apocrypha.png" \
			"$(ICONDIR)/$${s}x$${s}/apps/apocrypha.png"; \
	done
	@for s in $(ICON_SIZES_2X); do \
		install -Dm0644 "assets/icons/hicolor/$${s}x$${s}@2/apps/apocrypha.png" \
			"$(ICONDIR)/$${s}x$${s}@2/apps/apocrypha.png"; \
	done
	install -d "$(APPDIR)"
	@sed -e 's|^Exec=.*|Exec=$(BINDIR)/apocrypha-launch %u|' \
		-e 's|^TryExec=.*|TryExec=$(BINDIR)/$(BINARY)|' \
		"assets/applications/apocrypha.desktop" > "$(APPDIR)/apocrypha.desktop"
	@update-desktop-database "$(APPDIR)" >/dev/null 2>&1 || true
	@gtk-update-icon-cache -q -t "$(ICONDIR)" >/dev/null 2>&1 || true
	@echo "installed $(BINDIR)/$(BINARY) + apocrypha-launch"
	@echo "installed icons under $(ICONDIR) and $(APPDIR)/apocrypha.desktop"
	@case ":$$PATH:" in *":$(BINDIR):"*) ;; *) printf 'note: %s is not on your PATH — add it, e.g.\n    export PATH="%s:$$PATH"\n' "$(BINDIR)" "$(BINDIR)" ;; esac

uninstall:
	rm -f "$(BINDIR)/$(BINARY)" "$(BINDIR)/apocrypha-launch" "$(APPDIR)/apocrypha.desktop"
	@for s in $(ICON_SIZES); do rm -f "$(ICONDIR)/$${s}x$${s}/apps/apocrypha.png"; done
	@for s in $(ICON_SIZES_2X); do rm -f "$(ICONDIR)/$${s}x$${s}@2/apps/apocrypha.png"; done
	@update-desktop-database "$(APPDIR)" >/dev/null 2>&1 || true
	@echo "removed apocrypha (binary, launcher, desktop entry, icons)"

# Update the installed copy from this checkout: fast-forward, rebuild, reinstall.
# (The release-download `apocrypha update` self-updater is plan task 7.5.)
update:
	git pull --ff-only
	$(MAKE) install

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

# Release tooling (2.7). GoReleaser is intentionally not a go.mod dependency;
# install the pinned tool separately:
#   GOBIN=$HOME/.local/bin go install github.com/goreleaser/goreleaser/v2@v2.18.3
GORELEASER ?= goreleaser

release-check:
	$(GORELEASER) check

snapshot:
	$(GORELEASER) release --snapshot --clean

release:
	$(GORELEASER) release --clean

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run --timeout 5m ./...; \
	else \
		echo "golangci-lint not installed; install it (go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0)"; \
		exit 1; \
	fi

# Every CI gate in workflow order with the workflow's linter pin and test floor
# (scripts/ci.sh reads both from .gitea/workflows/ci.yaml).
ci:
	./scripts/ci.sh

# Link the tracked hooks into this clone's .git/hooks (no commits on main,
# gofmt on staged Go files). Links rather than core.hooksPath, so any hooks
# already in .git/hooks or a global hooks setup keep working.
hooks:
	@d=$$(git rev-parse --git-common-dir)/hooks; mkdir -p "$$d"; \
	for h in .githooks/*; do ln -sfn "$(CURDIR)/$$h" "$$d/$$(basename $$h)"; echo "linked $$h"; done

tidy:
	$(GO) mod tidy

cover:
	$(GO) test -count=1 -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

clean:
	rm -rf bin dist coverage.out test-results.json
