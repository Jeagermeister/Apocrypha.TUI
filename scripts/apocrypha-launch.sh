#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Apocrypha.TUI contributors
#
# apocrypha-launch — start Apocrypha in a terminal whose window class/app-id is
# "Apocrypha". That is what lets GNOME Shell / KDE Plasma / XFCE group the
# window under apocrypha.desktop and show the Apocrypha icon in the dock or
# panel instead of the terminal emulator's icon (matched via StartupWMClass).
#
# `make install` puts this next to the binary; the .desktop entry calls it.
# Set APOCRYPHA_BIN to point at a different binary.
set -u

# `make install` puts this script next to the binary, so prefer that over a
# PATH lookup: GUI sessions often never source .profile, leaving
# ~/.local/bin off PATH and the dock icon dead (P2-24).
if [ -n "${APOCRYPHA_BIN:-}" ]; then
    BIN="$APOCRYPHA_BIN"
else
    self="$(readlink -f "$0" 2>/dev/null || echo "$0")"
    BIN="$(dirname "$self")/apocrypha"
    if [ ! -x "$BIN" ]; then
        BIN="$(command -v apocrypha 2>/dev/null || echo apocrypha)"
    fi
fi
if ! command -v "$BIN" >/dev/null 2>&1; then
    echo "apocrypha-launch: '$BIN' not found — run 'make install' first" >&2
    exit 1
fi

# Prefer terminals that accept an explicit window class / app id.
if command -v kitty >/dev/null 2>&1; then
    exec kitty --class Apocrypha --title Apocrypha "$BIN" "$@"
fi
if command -v foot >/dev/null 2>&1; then
    exec foot --app-id=Apocrypha --title Apocrypha "$BIN" "$@"
fi
if command -v alacritty >/dev/null 2>&1; then
    exec alacritty --class Apocrypha --title Apocrypha -e "$BIN" "$@"
fi
if command -v konsole >/dev/null 2>&1; then
    exec konsole --class Apocrypha -p tabtitle=Apocrypha -e "$BIN" "$@"
fi
if command -v xfce4-terminal >/dev/null 2>&1; then
    exec xfce4-terminal --class=Apocrypha --title=Apocrypha -x "$BIN" "$@"
fi
if command -v gnome-terminal >/dev/null 2>&1; then
    exec gnome-terminal --class=Apocrypha --title=Apocrypha -- "$BIN" "$@"
fi
if command -v kgx >/dev/null 2>&1; then
    # GNOME Console has no class flag; StartupWMClass still usually matches.
    exec kgx --title Apocrypha -- "$BIN" "$@"
fi
if command -v x-terminal-emulator >/dev/null 2>&1; then
    exec x-terminal-emulator -e "$BIN" "$@"
fi

echo "apocrypha-launch: no supported terminal emulator found" >&2
exit 1
