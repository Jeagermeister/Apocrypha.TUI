#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Apocrypha.TUI contributors
#
# Configure Firefox (native Linux build) to hand nxm:// links to the xdg
# default handler without an "open with" chooser every time.
#
# Chrome and Firefox differ here: Chrome asks xdg-open directly, while Firefox
# controls external schemes through network.protocol-handler.* preferences and
# otherwise prompts on first use. This script appends an idempotent block to
# the default profile's user.js; restart Firefox afterwards.
#
# The xdg side is still required:
#   apocrypha associate-nxm
set -eu

profile_root="${XDG_CONFIG_HOME:-$HOME/.config}/mozilla/firefox"
if [ ! -d "$profile_root" ]; then
    profile_root="$HOME/.mozilla/firefox"
fi

profile=""
if [ -f "$profile_root/profiles.ini" ]; then
    profile=$(awk -F= '
        /^\[/ { section=$0; path="" }
        /^Path=/ { path=$2 }
        /^Default=/ {
            if (section ~ /^\[Install/ && $2 != "1") { print $2; exit }
            if (section ~ /^\[Profile/ && $2 == "1" && path != "") { print path; exit }
        }
    ' "$profile_root/profiles.ini")
fi
if [ -z "$profile" ]; then
    profile=$(find "$profile_root" -maxdepth 1 -type d -name '*.default-release' -printf '%f\n' 2>/dev/null | head -1)
fi
if [ -z "$profile" ] || [ ! -d "$profile_root/$profile" ]; then
    echo "setup-firefox-nxm: no Firefox default profile found under $profile_root" >&2
    exit 1
fi

userjs="$profile_root/$profile/user.js"
marker="Apocrypha nxm:// handler"
if [ -f "$userjs" ] && grep -qF "$marker" "$userjs"; then
    echo "✓ Firefox profile already configured: $userjs"
else
    cat >> "$userjs" <<'EOF'

// Apocrypha nxm:// handler — allow Nexus "Mod Manager Download" links to use
// the xdg default handler (apocrypha.desktop) without a chooser prompt.
user_pref("network.protocol-handler.external.nxm", true);
user_pref("network.protocol-handler.expose.nxm", true);
user_pref("network.protocol-handler.warn-external.nxm", false);
EOF
    echo "✓ configured Firefox profile: $userjs"
fi

echo "Restart Firefox, then use Nexus 'Mod Manager Download' (nxm://)."
echo "Also ensure the xdg handler is registered: apocrypha associate-nxm"
