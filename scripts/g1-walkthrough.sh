#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Apocrypha.TUI contributors
#
# G1 GATE — scripted headless walkthrough on a real Steam game.
#
# The keystone artifact of Phase 1 (Plan 03): proves the whole headless core
# — detection → manage → baseline adoption → mod deploy → steady state →
# external-change ingest → clone → pure A→B switch → revert → real launch →
# reset-to-vanilla → unmanage — on a REAL multi-GB game folder, asserting on
# the stable --json contracts (D16: the gate never parses prose).
#
# The session is recorded to docs/g1-session-<ts>-<appid>.md as it runs.
#
# Evidence integrity (P2-20/P2-22): the gate always rebuilds unless
# APOCRYPHA_BIN is set, refuses a `dev` or non-HEAD binary, refuses a
# tracked-dirty tree (G1_ALLOW_DIRTY=1 stamps it as dirty instead), and
# records the binary sha256 + full commit + provenance in the session header.
# On failure it best-effort resets/unmanages the test installation and removes
# the G1Probe directory (P2-23).
#
# Usage:
#   make build && ./scripts/g1-walkthrough.sh              # Subnautica (default)
#   G1_APPID=275850 ./scripts/g1-walkthrough.sh            # No Man's Sky
#   G1_APPID=261550 ./scripts/g1-walkthrough.sh            # Bannerlord (Proton lane)
#   G1_SKIP_LAUNCH=1 ./scripts/g1-walkthrough.sh           # dry pass (no human at keyboard)
#
# Env knobs:
#   G1_APPID        steam appid to run against        (default 264710 Subnautica)
#   G1_DATA         isolated XDG data root            (default /tmp/apocrypha-g1 — wiped at start)
#   G1_SKIP_LAUNCH  1 = skip the interactive launch step (exit criterion pending)
#   G1_STEAM_ROOT   detect from a specific Steam root (fixtures/self-test only)
#   G1_MIN_FILES    minimum indexed files for a "real game" (default 1000)
#   G1_MIN_BYTES    OR minimum indexed bytes (default 500 MB) — pak-heavy games
#                   (No Man's Sky: 33 GB in 145 .pak files) trip a files-only test
#   G1_ALLOW_DIRTY  1 = allow a tracked-dirty tree (the session is stamped
#                   "dirty (allowed)" — never use this for a keystone artifact)
#   APOCRYPHA_BIN   binary to exercise (skips the rebuild; still version-checked)
#
# Requirements: bash, python3, coreutils (GNU stat/date), Steam RUNNING for
# the launch step (xdg-open hands steam://run to the client; the reaper wait
# needs it). The gate never touches your real Apocrypha datastore (isolated
# XDG dirs under $G1_DATA) — but it DOES write probe files into the game
# folder and removes them again at reset; the vanilla files are asserted
# byte-for-byte untouched (mtime invariant) at the end.

set -u

APPID="${G1_APPID:-264710}"
DATA_ROOT="${G1_DATA:-/tmp/apocrypha-g1}"
SKIP_LAUNCH="${G1_SKIP_LAUNCH:-0}"
STEAM_ROOT="${G1_STEAM_ROOT:-}"
MIN_FILES="${G1_MIN_FILES:-1000}"
MIN_BYTES="${G1_MIN_BYTES:-500000000}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(dirname "$SCRIPT_DIR")"
cd "$REPO" || exit 1
BIN="${APOCRYPHA_BIN:-bin/apocrypha}"

SESSION="docs/g1-session-$(date +%Y%m%d-%H%M%S)-${APPID}.md"
mkdir -p docs
TMP="$(mktemp -d /tmp/opencode/g1-XXXXXX 2>/dev/null || mktemp -d)"

# isolated XDG — but NOT XDG_RUNTIME_DIR: steam:// handoff needs the real
# session bus/xdg-open.
export XDG_DATA_HOME="$DATA_ROOT/data"
export XDG_CONFIG_HOME="$DATA_ROOT/config"
export XDG_STATE_HOME="$DATA_ROOT/state"
export XDG_CACHE_HOME="$DATA_ROOT/cache"

PASS=0; FAIL=0; STEP=0; STEP_NAME=""; STEP_START=0
TOTAL_START=$(date +%s%3N)
LAUNCH_RAN=0

log()  { printf '%s\n' "$*" | tee -a "$SESSION"; }
note() { printf '%s\n' "$*" | tee -a "$SESSION" >&2; }

# Failure cleanup (P2-23): a mid-gate failure must not leave the owner's real
# game folder modified or the installation managed. Best-effort and quiet.
GATE_MANAGED=0
GATE_UNMANAGED=0
GATE_PROBE_DIR=""
cleanup() {
  local rc=$?
  trap - EXIT
  rm -rf "$TMP"
  if [ "$rc" -eq 0 ]; then
    return 0
  fi
  if [ -n "${GATE_PROBE_DIR:-}" ]; then
    rm -rf "$GATE_PROBE_DIR"
  fi
  if [ "$GATE_MANAGED" = 1 ] && [ "$GATE_UNMANAGED" = 0 ] && [ -x "$BIN" ]; then
    note ""
    note "cleanup: gate failed — resetting/unmanaging the test installation"
    "$BIN" loadout reset --game "$APPID" --json >/dev/null 2>&1 || true
    "$BIN" game unmanage "$APPID" --keep-files --json >/dev/null 2>&1 || true
    note "cleanup: G1Probe removed and the installation unmanaged (if it was still managed)"
  fi
}
trap cleanup EXIT

step() {
  STEP=$((STEP + 1)); STEP_NAME="$*"; STEP_START=$(date +%s%3N)
  log ""
  log "### Step ${STEP}: $*"
}
ok() {
  PASS=$((PASS + 1))
  log "- ✅ PASS: $* ($(( $(date +%s%3N) - STEP_START )) ms into step)"
}
die() {
  FAIL=$((FAIL + 1))
  log "- ❌ FAIL: $*"
  log ""
  log "## Verdict: **GATE FAILED** at step ${STEP} (${STEP_NAME})"
  note ""
  note "G1 FAILED at step ${STEP}: $*"
  note "session record: $SESSION"
  exit 1
}

# run <args...> — executes the binary, captures stdout to $TMP/last.json,
# tees the command + (truncated) output into the session record.
run() {
  local rc=0
  log '```console'
  log "\$ apocrypha $*"
  "$BIN" "$@" >"$TMP/last.json" 2>"$TMP/last.err" || rc=$?
  head -n 40 "$TMP/last.json" | sed 's/^/  /' | tee -a "$SESSION"
  if [ $rc -ne 0 ]; then
    log "  (exit $rc)"
    head -n 10 "$TMP/last.err" | sed 's/^/  stderr: /' | tee -a "$SESSION"
  fi
  log '```'
  return $rc
}

# jassert "description" "<python expr over d = parsed last.json>"
jassert() {
  if python3 -c "
import json, sys
d = json.load(open('$TMP/last.json'))
sys.exit(0 if ($2) else 1)
"; then ok "$1"; else die "$1 — assertion failed: $2 (output in $TMP/last.json)"; fi
}

# jget "<python expr over d>" — echo a value out of last.json
jget() {
  python3 -c "import json; d = json.load(open('$TMP/last.json')); print($1)"
}

# fassert "description" <shell test...>
fassert() {
  local desc="$1"; shift
  if "$@" >/dev/null 2>&1; then ok "$desc"; else die "$desc"; fi
}

steam_root_args() { if [ -n "$STEAM_ROOT" ]; then printf '%s' "--steam-root $STEAM_ROOT"; fi; }

# ---------------------------------------------------------------------------
# header — provenance gate (P2-20/P2-22)
# ---------------------------------------------------------------------------
# Always rebuild a dev binary (a stale bin/ must not stamp the artifact);
# APOCRYPHA_BIN opts out of the build but is still version-checked below.
if [ -z "${APOCRYPHA_BIN:-}" ]; then
  note "building $BIN ..."
  make build >/dev/null || { note "make build failed"; exit 1; }
fi
[ -x "$BIN" ] || { note "binary $BIN not found — run 'make build'"; exit 1; }

HEAD_SHORT=$(git rev-parse --short HEAD 2>/dev/null || echo '?')
HEAD_FULL=$(git rev-parse HEAD 2>/dev/null || echo '?')
TRACKED_DIRTY=$(git status --porcelain --untracked-files=no 2>/dev/null | wc -l | tr -d ' ')
UNTRACKED=$(git status --porcelain 2>/dev/null | grep -c '^??' || true)
BIN_VERSION=$("$BIN" version --json 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin).get("version",""))' 2>/dev/null || true)
BIN_SHA=$(sha256sum "$BIN" | cut -d' ' -f1)

PROVENANCE="clean"
if [ "$TRACKED_DIRTY" != "0" ]; then
  if [ "${G1_ALLOW_DIRTY:-0}" = "1" ]; then
    PROVENANCE="DIRTY (allowed: ${TRACKED_DIRTY} tracked)"
  else
    PROVENANCE="DIRTY (blocked: ${TRACKED_DIRTY} tracked)"
  fi
elif [ "$UNTRACKED" != "0" ]; then
  PROVENANCE="clean tracked, ${UNTRACKED} untracked"
fi

log "# G1 gate session — $(date -u '+%Y-%m-%d %H:%M:%S UTC')"
log ""
log "| | |"
log "| --- | --- |"
log "| appid | ${APPID} |"
log "| version | ${BIN_VERSION} |"
log "| binary | ${BIN} (sha256 ${BIN_SHA}) |"
log "| commit | ${HEAD_FULL} (${HEAD_SHORT}) |"
log "| provenance | ${PROVENANCE} |"
log "| host | $(uname -srmo), $(nproc) logical CPUs |"
log "| data root | ${DATA_ROOT} (isolated XDG — wiped for this run) |"
log "| launch step | $([ "$SKIP_LAUNCH" = 1 ] && echo 'SKIPPED (dry pass)' || echo 'live (interactive)') |"

if [ "$HEAD_SHORT" = "?" ]; then
  die "not a git checkout — the gate needs a versioned build"
fi
if [ -z "$BIN_VERSION" ] || [ "$BIN_VERSION" = "dev" ]; then
  die "binary is not version-stamped (${BIN_VERSION:-empty}) — rebuild with 'make build'"
fi
case "$BIN_VERSION" in
  *"$HEAD_SHORT"*) ;;
  *) die "binary ${BIN_VERSION} does not contain HEAD ${HEAD_SHORT} — rebuild (or fix APOCRYPHA_BIN)" ;;
esac
if [ "$TRACKED_DIRTY" != "0" ] && [ "${G1_ALLOW_DIRTY:-0}" != "1" ]; then
  die "tracked tree is dirty (${TRACKED_DIRTY} file(s)) — commit/stash before a keystone run (G1_ALLOW_DIRTY=1 records it as dirty instead)"
fi
rm -rf "$DATA_ROOT"
mkdir -p "$XDG_DATA_HOME" "$XDG_CONFIG_HOME" "$XDG_STATE_HOME" "$XDG_CACHE_HOME"

SR_ARGS=""
[ -n "$STEAM_ROOT" ] && SR_ARGS="--steam-root $STEAM_ROOT"

# ---------------------------------------------------------------------------
step "pre-flight — detection, registry annotation, PrimaryFile on disk"
# ---------------------------------------------------------------------------
run game list --json $SR_ARGS || die "game list failed"
jassert "appid ${APPID} detected" "any(r['store_id'] == '${APPID}' for r in d)"
jassert "annotated SUPPORTED by the registry (D17)" \
  "next(r for r in d if r['store_id'] == '${APPID}')['supported']"
GAME_PATH=$(jget "next(r['path'] for r in d if r['store_id'] == '${APPID}')")
GATE_PROBE_DIR="$GAME_PATH/G1Probe"
PRIMARY_FILE=$(jget "next(r['primary_file'] for r in d if r['store_id'] == '${APPID}')")
GAME_MODULE=$(jget "next(r['module'] for r in d if r['store_id'] == '${APPID}')")
GAME_OS=$(jget "next(r['target_os'] for r in d if r['store_id'] == '${APPID}')")
GAME_SIZE=$(jget "next(r['size_on_disk'] for r in d if r['store_id'] == '${APPID}')")
log "- game: \`${GAME_PATH}\` (module=${GAME_MODULE}, os=${GAME_OS}, size=${GAME_SIZE} bytes)"
fassert "game directory exists" test -d "$GAME_PATH"
# D17: PrimaryFile paths were registered best-known — verify against reality
fassert "registry PrimaryFile exists on disk (D17 verification): ${PRIMARY_FILE}" \
  test -f "$GAME_PATH/$PRIMARY_FILE"
# pick a large vanilla file for the mtime invariant (the no-rewrite guarantee)
BIG_FILE=$(find "$GAME_PATH" -type f -size +50M -print -quit 2>/dev/null)
[ -n "$BIG_FILE" ] || BIG_FILE=$(find "$GAME_PATH" -type f -print -quit 2>/dev/null)
[ -n "$BIG_FILE" ] || die "no files found under ${GAME_PATH}"
BIG_MTIME=$(stat -c %Y "$BIG_FILE")
BIG_SHA=$(sha256sum "$BIG_FILE" | cut -d' ' -f1)
log "- invariant file: \`${BIG_FILE#${GAME_PATH}/}\` (mtime ${BIG_MTIME}, sha256 ${BIG_SHA} — both must survive the whole gate unchanged)"

# ---------------------------------------------------------------------------
step "game manage — promote detection, create first loadout (no sync yet)"
# ---------------------------------------------------------------------------
run game manage "$APPID" --no-sync --json $SR_ARGS || die "game manage failed"
jassert "installation registered" "d['installation_id'] > 0"
jassert "first loadout created (short name A)" "d['loadout_id'] > 0 and d['short_name'] == 'A'"
INSTALL_ID=$(jget "d['installation_id']")
LOADOUT_A=$(jget "d['loadout_id']")
GATE_MANAGED=1

# ---------------------------------------------------------------------------
step "first sync — baseline adoption of the REAL game folder (1.7b)"
note "  hashing the full game folder — this is the cold-index perf data point..."
# ---------------------------------------------------------------------------
run loadout sync "$LOADOUT_A" --json || die "first sync failed"
jassert "baseline adopted: ZERO files ingested (no whole-game override ingest)" \
  "d['ingested'] == 0"
jassert "nothing extracted/deleted/backed up on adoption" \
  "d['extracted'] == 0 and d['deleted'] == 0 and d['backed_up'] == 0"
jassert "index saw a real game (>= ${MIN_FILES} files or >= ${MIN_BYTES} bytes)" \
  "d['index']['files'] >= ${MIN_FILES} or d['index']['bytes'] >= ${MIN_BYTES}"
log "- 📈 index: **$(jget "d['index']['files']") files, $(jget "d['index']['bytes']") bytes** in $(jget "d['elapsed_ms']") ms total ($(jget "d['index']['hashed']") hashed / $(jget "d['index']['reused']") reused)"

# ---------------------------------------------------------------------------
step "add-file — install a probe mod into the loadout (headless install primitive)"
# ---------------------------------------------------------------------------
PROBE_SRC="$TMP/probe_mod.txt"
echo "G1 probe mod content $(date +%s%N)" > "$PROBE_SRC"
PROBE_SHA=$(sha256sum "$PROBE_SRC" | cut -d' ' -f1)
run loadout add-file "$LOADOUT_A" "G1Probe/probe_mod.txt" "$PROBE_SRC" --json || die "add-file failed"
jassert "content-addressed with the correct sha256" "d['sha256'] == '${PROBE_SHA}'"
jassert "fresh mod group + item created" "d['group_id'] > 0 and d['item_id'] > 0"

# ---------------------------------------------------------------------------
step "deploy sync — the probe extracts into the game folder"
# ---------------------------------------------------------------------------
run loadout sync "$LOADOUT_A" --json || die "deploy sync failed"
jassert "exactly the probe extracted" "d['extracted'] == 1 and d['ingested'] == 0"
fassert "probe file on disk with deployed content" test -f "$GAME_PATH/G1Probe/probe_mod.txt"
CONTENT=$(cat "$GAME_PATH/G1Probe/probe_mod.txt")
[ "$CONTENT" = "$(cat "$PROBE_SRC")" ] && ok "deployed content matches" || die "deployed content mismatch"

# ---------------------------------------------------------------------------
step "steady state — re-sync is quiet; diff agrees"
# ---------------------------------------------------------------------------
run loadout sync "$LOADOUT_A" --json || die "steady sync failed"
jassert "quiet steady state (all counters zero)" \
  "d['extracted'] == 0 and d['ingested'] == 0 and d['deleted'] == 0 and d['backed_up'] == 0"
run loadout diff "$LOADOUT_A" --json || die "diff failed"
jassert "diff projects no changes" "len(d) > 0 and all(e['change'] == 'None' for e in d)"

# ---------------------------------------------------------------------------
step "external change — a file appears in the game folder → ingested, not clobbered"
# ---------------------------------------------------------------------------
echo "external edit during G1 $(date +%s%N)" > "$GAME_PATH/G1Probe/external_edit.dat"
run loadout sync "$LOADOUT_A" --json || die "ingest sync failed"
jassert "external file ingested + backed up (never blind-overwritten)" \
  "d['ingested'] == 1 and d['backed_up'] == 1"
run loadout revisions --loadout "$LOADOUT_A" --json || die "revisions failed"
jassert "revisions attributed to the loadout (TrackedEntities analog)" "len(d) >= 4"
REV_COUNT=$(jget "len(d)")
log "- journal: ${REV_COUNT} revisions touch loadout ${LOADOUT_A} so far"

# ---------------------------------------------------------------------------
step "clone + pure A→B switch — shared files are NOT rewritten"
# ---------------------------------------------------------------------------
run loadout clone "$LOADOUT_A" --name "G1 B" --json || die "clone failed"
jassert "clone got a fresh id + short name" "d['id'] != ${LOADOUT_A} and d['short_name'] == 'B'"
LOADOUT_B=$(jget "d['id']")
PROBE_B_SRC="$TMP/probe_mod_b.txt"
echo "G1 probe B content $(date +%s%N)" > "$PROBE_B_SRC"
run loadout add-file "$LOADOUT_B" "G1Probe/probe_mod.txt" "$PROBE_B_SRC" --json || die "add-file B failed"
run loadout switch "$LOADOUT_B" --json || die "switch failed"
jassert "switch extracted ONLY the differing file" "d['extracted'] == 1"
jassert "switch never ingests (pure apply — BuildProcessRun semantics)" "d['ingested'] == 0"
CONTENT_B=$(cat "$GAME_PATH/G1Probe/probe_mod.txt")
[ "$CONTENT_B" = "$(cat "$PROBE_B_SRC")" ] && ok "B's probe version deployed" || die "B probe content mismatch"
MTIME_NOW=$(stat -c %Y "$BIG_FILE")
[ "$MTIME_NOW" = "$BIG_MTIME" ] && ok "vanilla file mtime unchanged through the switch (no-rewrite guarantee :352-391)" \
  || die "vanilla file was rewritten by the switch (mtime ${BIG_MTIME} → ${MTIME_NOW})"
run loadout list --game "$APPID" --json || die "list failed"
jassert "B is the active loadout" "next(r for r in d if r['id'] == ${LOADOUT_B})['active']"

# ---------------------------------------------------------------------------
step "revert — journal inverse-apply demotes the model; disk data is preserved"
# ---------------------------------------------------------------------------
run loadout revisions --json || die "revisions (head) failed"
R_BEFORE=$(jget "d[-1]['id']")
log "- revert target: revision ${R_BEFORE} (head before the next install)"
REV_SRC="$TMP/revert_probe.txt"
echo "G1 revert probe $(date +%s%N)" > "$REV_SRC"
run loadout add-file "$LOADOUT_A" "G1Probe/revert_probe.txt" "$REV_SRC" --json || die "add-file revert-probe failed"
run loadout sync "$LOADOUT_A" --json || die "sync after revert-probe install failed"
jassert "swap back to A extracted both probes (B→A version + new file)" \
  "d['extracted'] == 2 and d['ingested'] == 0"
run journal revert "$R_BEFORE" --yes --json || die "revert failed"
jassert "revert committed a new revision" "d['revision'] > ${R_BEFORE}"
jassert "revert is explicit about its global scope (installations reported)" "len(d.get('installations', [])) >= 1"
run loadout sync "$LOADOUT_A" --json || die "re-sync after revert failed"
jassert "the reverted install's file is now EXTERNAL → re-ingested (model rewound, data preserved)" \
  "d['ingested'] == 1"
fassert "revert_probe file still on disk (never destroyed by revert)" \
  test -f "$GAME_PATH/G1Probe/revert_probe.txt"

# ---------------------------------------------------------------------------
step "launch — the real play cycle: apply → steam://run → reaper wait → ingest (1.7 exit criterion)"
# ---------------------------------------------------------------------------
if [ "$SKIP_LAUNCH" = 1 ]; then
  log "- ⏭️  SKIPPED (G1_SKIP_LAUNCH=1) — the 1.7 exit criterion stays pending a live run"
else
  note ""
  note "════════════════════════════════════════════════════════════════"
  note "  The game launches NOW (Steam must be running)."
  note "  Play or idle as you like — the command BLOCKS until you close"
  note "  the game (Steam reaper wait), then the post-run sync ingests"
  note "  whatever changed. Close the game to continue the gate."
  note "════════════════════════════════════════════════════════════════"
  note ""
  run launch --game "$APPID" --json || die "launch cycle failed"
  jassert "launch payload present (not an empty/renamed JSON shape)" "len(d) > 0"
  jassert "pre-run apply report present" "d['pre_sync'] is not None"
  jassert "post-run ingest report present (run cycle completed)" "d['post_sync'] is not None"
  jassert "no launch error" "'launch_error' not in d or d['launch_error'] == ''"
  jassert "launch JSON exposes the wait-time contract" "'launch_wait_ms' in d"
  # A transient Steam helper can satisfy a bare reaper wait; a real play
  # session cannot end in seconds. Require at least a minute of tracked wait
  # so the keystone evidence cannot be forged by a short-lived process (P1-6).
  jassert "launch tracked a real session (waited >= 60s)" "d.get('launch_wait_ms', 0) >= 60000"
  log "- launch wait: **$(jget "d.get('launch_wait_ms', -1)") ms** (the tracked session; ≥60 s required)"
  log "- post-run ingest: $(jget "d['post_sync']['ingested']") file(s) ingested, $(jget "d['post_sync']['backed_up']") backed up (saves usually live outside the game folder — 0 is normal)"
  LAUNCH_RAN=1
fi

# ---------------------------------------------------------------------------
step "reset to vanilla — everything deployed/ingested leaves; the game itself stays"
# ---------------------------------------------------------------------------
run loadout reset --game "$APPID" --json || die "reset failed"
jassert "reset deleted the three probe files" "d['deleted'] >= 3"
run status --json || die "status (backup evidence) failed"
jassert "every deleted file's content is archived in the CAS (backup-before-delete; probe content is archived at install/ingest time, so no NEW backups were needed)" \
  "d['cas_blobs'] >= 3"
fassert "G1Probe directory is gone (empty-dir cleanup climbed it)" \
  test ! -d "$GAME_PATH/G1Probe"
fassert "vanilla PrimaryFile untouched" test -f "$GAME_PATH/$PRIMARY_FILE"
fassert "vanilla big file untouched" test -f "$BIG_FILE"
MTIME_NOW=$(stat -c %Y "$BIG_FILE")
[ "$MTIME_NOW" = "$BIG_MTIME" ] && ok "vanilla mtime still unchanged after reset" \
  || die "reset rewrote a vanilla file"
run loadout list --game "$APPID" --json || die "list after reset failed"
jassert "no loadout is active after reset (marker retracted)" "len(d) >= 1 and all(not r['active'] for r in d)"

# ---------------------------------------------------------------------------
step "unmanage — teardown: loadouts deleted, pins released, GC, identity row dropped"
# ---------------------------------------------------------------------------
run game unmanage "$APPID" --keep-files --gc --json || die "unmanage failed"
jassert "unmanaged installation ${INSTALL_ID}" "d['unmanaged'] == ${INSTALL_ID}"
GATE_UNMANAGED=1
run loadout list --json || die "list after unmanage failed"
jassert "no loadouts remain" "len(d) == 0"
run status --json || die "status failed"
jassert "installation row dropped" "len(d['installations']) == 0"
jassert "GC reclaimed every blob (roots gone with the loadouts)" "d['cas_blobs'] == 0"
fassert "game folder intact (--keep-files): PrimaryFile present" test -f "$GAME_PATH/$PRIMARY_FILE"

# ---------------------------------------------------------------------------
step "final invariants — the invariant game file is content-identical to pre-gate"
# ---------------------------------------------------------------------------
MTIME_NOW=$(stat -c %Y "$BIG_FILE")
[ "$MTIME_NOW" = "$BIG_MTIME" ] \
  && ok "THE mtime invariant: a vanilla game file survived the entire gate untouched" \
  || die "vanilla file mtime changed (${BIG_MTIME} → ${MTIME_NOW})"
BIG_SHA_NOW=$(sha256sum "$BIG_FILE" | cut -d' ' -f1)
[ "$BIG_SHA_NOW" = "$BIG_SHA" ] \
  && ok "THE content invariant: sha256 unchanged through the entire gate" \
  || die "vanilla file content changed (${BIG_SHA} → ${BIG_SHA_NOW})"
run game list --json $SR_ARGS || die "final game list failed"
jassert "the game is still detected (unmanaged but visible)" \
  "any(r['store_id'] == '${APPID}' for r in d)"

# ---------------------------------------------------------------------------
TOTAL_MS=$(( $(date +%s%3N) - TOTAL_START ))
log ""
log "## Verdict"
if [ "$LAUNCH_RAN" = 1 ]; then
  log "**G1: PASS** — ${PASS}/${PASS} assertions across ${STEP} steps in $(( TOTAL_MS / 1000 ))s (live launch included)."
  note ""
  note "G1 PASS — ${PASS} assertions, ${STEP} steps, $(( TOTAL_MS / 1000 ))s. Session: $SESSION"
else
  log "**G1: PASS (dry)** — ${PASS}/${PASS} assertions across ${STEP} steps in $(( TOTAL_MS / 1000 ))s, but the launch step was SKIPPED: the 1.7 exit criterion (launch a real game and track its exit) is still pending a live run."
  note ""
  note "G1 PASS (dry — launch skipped). Session: $SESSION"
fi
exit 0
