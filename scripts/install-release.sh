#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Apocrypha.TUI contributors
#
# Install an extracted release archive without sudo:
#
#   tar -xzf apocrypha_0.1.0_linux_amd64.tar.gz
#   cd apocrypha_0.1.0_linux_amd64
#   ./install.sh                 # ~/.local
#   PREFIX=/usr sudo -E ./install.sh   # system-wide, for package managers
#
# The archive layout is the same one the .deb/.rpm/Arch packages use:
#   apocrypha, apocrypha-launch, share/applications, share/icons/hicolor
set -eu

PREFIX=${PREFIX:-"$HOME/.local"}
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BINDIR="$PREFIX/bin"
APPDIR="$PREFIX/share/applications"
ICONDIR="$PREFIX/share/icons/hicolor"

if [ ! -x "$ROOT/apocrypha" ]; then
    echo "install.sh: apocrypha binary not found next to $0" >&2
    exit 1
fi

install -d "$BINDIR" "$APPDIR"
install -m 0755 "$ROOT/apocrypha" "$BINDIR/apocrypha"
install -m 0755 "$ROOT/apocrypha-launch" "$BINDIR/apocrypha-launch"
install -m 0644 "$ROOT/share/applications/apocrypha.desktop" \
    "$APPDIR/apocrypha.desktop"

# Copy the hicolor tree, preserving the size/apps hierarchy. `find` keeps
# this POSIX-sh; a missing icon tree is not fatal.
if [ -d "$ROOT/share/icons/hicolor" ]; then
    find "$ROOT/share/icons/hicolor" -type f -print | while IFS= read -r icon; do
        rel=${icon#"$ROOT/share/icons/hicolor/"}
        install -Dm0644 "$icon" "$ICONDIR/$rel"
    done
fi

# Best-effort desktop/icon cache refresh; neither tool is required.
if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$APPDIR" >/dev/null 2>&1 || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t "$ICONDIR" >/dev/null 2>&1 || true
fi

echo "installed $BINDIR/apocrypha + apocrypha-launch"
echo "installed $APPDIR/apocrypha.desktop and hicolor icons"
case ":${PATH:-}:" in
    *":$BINDIR:"*) ;;
    *) echo "note: $BINDIR is not on PATH — add it, e.g. export PATH=\"$BINDIR:\$PATH\"" ;;
esac
echo "optional: apocrypha associate-nxm   # register nxm:// for Nexus one-click installs"
