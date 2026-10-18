# Review triage — 2026-10-17

Source: [`05-AI-Review-2026-10-17.md`](05-AI-Review-2026-10-17.md) (independent
review of `main@f27ec4e`). This file tracks what was verified, fixed, deferred,
or sent back to the owner for a decision.

Branch for the first slice: `fix/1.8-concurrency-lifecycle`.

## Verification

Every cited finding was re-checked against the tree before acting. The
review's mechanical rule-table re-derivation and its "fine" list were accepted
without redoing the 206-row audit (the repo's own generator test already pins
it). `make build`, `go vet ./...`, the full suite, and the `-race` lane are
green on this branch.

## Fixed in this slice (Phase 1.8)

| Finding | Fix | Where |
|---|---|---|
| **P0-1** concurrent applies | TUI busy guard (`runAction`) + per-installation lock in `Services`; executor cached per installation | `internal/ui/tui/root.go`, `internal/app/services.go` |
| **P1-1** GC grace disabled | production GC passes `gcMinAge = 1h`; GC serialized | `internal/app/services.go` |
| **P1-3** delete active loadout fails | `DesiredProvider` rejects only absent rows, not soft-deleted ones; GC roots include `kind='deleted'`; real-hook integration test | `internal/app/services.go`, `internal/app/concurrency_test.go` |
| **P1-4** override precedence | `JournalPut` retracts the opposite kind in the same revision; test proves one row per path | `internal/domain/loadout/overrides.go`, `overrides_test.go` |
| **P1-5** exe-in-use inert under Proton | probe scans `/proc/<pid>/maps` (mmap-loaded PEs) and stops treating `EACCES` as "in use"; tests for both | `internal/sync/executor/guard.go`, `guard_test.go` |
| **P1-6** launch evidence | `launch_wait_ms` in `launch --json`; G1 live step requires ≥60 s; **live-verified on NMS 2026-10-17: 50/50, 152 s tracked session** (`docs/g1-session-20261017-204150-275850.md`) | `internal/app/launch.go`, `cmd/apocrypha/launch.go`, `scripts/g1-walkthrough.sh`, `internal/platform/linux/launch.go` |
| **P1-7** ctrl+C trapped | ctrl+C checked before the dialog/overlay trap; regression test | `internal/ui/shell/shell.go`, `internal/ui/tui/root_test.go` |
| **P1-8** About `git fetch` on event loop | update check runs in a `tea.Cmd`; result delivered on the loop | `internal/ui/shell/about.go`, `shell.go`, tests |
| **P1-9** synchronous snapshot rebuild | reload is a `tea.Cmd` (`snapshotMsg`) instead of an inline `LoadSnapshot` | `internal/ui/tui/root.go` |
| **P1-10** quit under in-flight actions | `tui.Run` derives a cancellable context, cancels on quit, waits (`Root.Wait`) before `a.Close()` | `internal/ui/tui/root.go` |
| **P2-1** extract records declared path | applied row stores the actually-written (`rel`) casing | `internal/sync/executor/actions.go` |
| **P2-2** backup-cap duplicate downgrade | duplicate hashes archived via a kept twin/already-present blob are deleted, not warned | `internal/sync/executor/actions.go` |
| **P2-3** archived backups unpinned | already-existing blobs now get an `AddRefTx` for this installation | `internal/sync/executor/actions.go` |
| **P2-5** GC never coalesces | executor cache (one `gcRunner` per installation) | `internal/app/services.go` |
| **P2-6** reset without baseline deletes everything | typed `ErrNoBaseline` refusal; test | `internal/app/services.go`, `concurrency_test.go` |
| **P2-7** revert reads outside the write tx | undo-set query moved inside `Journal.Revise` | `internal/store/journal/history.go` |
| **P2-9** palette not windowed | selection windowed; `(no matches)` state | `internal/ui/shell/palette.go` |
| **P2-11** toast prefix / dialog noise (partial) | severity prefix normalized; dialog bookkeeping not toasted; **expiry still open** | `internal/ui/shell/shell.go` |
| **P2-12** Games footer truncated | `vis = height - 6` | `internal/ui/screens/games/games.go` |
| **P2-13** cursor not re-clamped | clamp cursor on snapshot shrink in all three screens | `screens/{games,game,mods}` |
| **P2-14** table SetSize leaves cursor off-screen | `refresh` calls `scrollToCursor` | `internal/ui/widgets/table/table.go` |
| **P2-15** diff errors render "clean" | `PendingKnown`; footer shows `? pending unknown` | `screens/snapshot.go`, `tui/load.go`, `screens/mods` |
| **P2-16** error path never reloads | error results also request a snapshot reload | `internal/ui/tui/root.go` |
| **P2-18** Jobs overlay advertises inert ctrl+J | copy now says `esc closes` | `internal/ui/shell/shell.go` |
| **P2-19** no apply confirm (partial) | `Cancel · Show diff · Apply` restored, Cancel default; other doc-18 deviations open | `internal/ui/tui/root.go` |
| **P2-21** `make lint` can't fail | fails closed when the linter is missing; real exit code otherwise | `Makefile` |
| **P2-22** version dirty-via-untracked | `VERSION` uses `git status --porcelain` (untracked counts) | `Makefile` |
| **P2-24** launcher needs PATH | defaults to the binary next to the launcher | `scripts/apocrypha-launch.sh` |
| **P2-25** no CI timeout | `timeout-minutes: 30` | `.gitea/workflows/ci.yaml` |
| **P2-26** test floor = 1 | floor at 250 individual passes | `.gitea/workflows/ci.yaml` |
| **P3-6** soft-deleted loadouts unrooted | GC roots query includes `kind='deleted'` | `internal/app/services.go` |
| **P3-17** toggle toast lacks the item name | root formats `✓ Enabled <name>` | `internal/ui/tui/root.go` |
| **P3-18** README drift | Phase 2 status, Go 1.27.1, desktop entry now opens the TUI | `README.md` |
| **P3-19** unpinned lint installer | `go install …@v2.15.0` | `.gitea/workflows/ci.yaml` |

New tests: concurrent sync serialization, delete-active integration, reset
without baseline, GC fresh-blob grace, override retraction, ctrl+C through a
dialog, busy guard, error reload, async About, palette windowing, the global
revert confirmation/installation report, the Manage dialog, `x`-unmanage on
the Game screen, and the empty-name warn.

Gate hardening (same branch): **P2-20** the gate now always rebuilds,
refuses a `dev`/non-HEAD binary and a tracked-dirty tree (with an explicit
`G1_ALLOW_DIRTY=1` override that stamps the session as dirty), and records the
binary sha256 + full commit + provenance; **P2-23** a failed run best-effort
resets/unmanages the test installation and removes `G1Probe`; **P3-21** the
vacuous `all(...)` assertions and the launch-key contract are fixed; the final
invariant is now sha256 + mtime, not just mtime. A deliberate mid-gate failure
was exercised: no residue, zero installations/loadouts/blobs left behind.

Follow-up owner decisions on the same branch: **P1-2** global `journal revert`
+ `--yes` (D23), **P2-4** wipe-and-reconverge documented + pinned (D26),
**P2-8** TUI/CLI manage auto-adopt (D24), **P2-19** doc-18 dialogs implemented
and the letter-key map blessed as D-UI-15 (D25). The G1 dry pass now reports
**43/43** (the revert step asserts the global scope).

## Owner decisions applied (2026-10-17)

- **P1-2 — revert scope:** owner chose **global verb + explicit confirmation**.
  `loadout revert` is removed; `journal revert <rev>` rewinds ALL loadouts and
  requires `--yes` (D23). Disk is untouched until each loadout is synced/reset.
- **P2-4 — applied rollback:** **document + pin** the wipe-and-reconverge
  behavior (D26). `RollbackAppliedAfter`'s doc now says so, and the existing
  test asserts the full wipe (`n == 2`) and the empty post-rollback state.
- **P2-8 — manage semantics:** TUI and CLI both auto-adopt the baseline via
  `Manager.CreateLoadout` (D24); the doc-02 Manage dialog fronts it.
- **P2-19 — doc-18 dialogs:** implemented manage/apply/unmanage confirms,
  empty-name warn, `x` = unmanage on the Game screen, and record a
  **D-UI-15** design-log amendment blessing the letter-key map (D25). F2/F9/F10
  remain additive aliases.

## Deferred (no owner decision needed yet)

| Finding | Question / recommendation |
|---|---|
| **P1-5 (live)** Proton probe | The code now scans maps, but the claim needs one live check with a Proton game running. Add the env-gated lane from test gap #8. Recommendation: run it on NMS during the G1 launch re-run. |
| **P2-10** palette completeness | Help/Messages/Jobs/About now appear. Screen commands and the D-UI-3 status segments are still missing; needs the doc-16 command registry. Recommendation: one registry shared by palette, hints, and keymap sheet. |
| **P2-17** CJK/columns | `%-30.30s` counts runes; needs one cell-aware row formatter. Recommendation: do it with the Library screen, where real mod names arrive. |
| **P3-1** symlinked game roots | `indexer.WalkDir` does not follow a symlinked root; `EvalSymlinks` on detected paths. |
| **P3-2** CAS export corruption | `Verify` exists but is not called on extract. Recommendation: verify-on-export (hashing is fast) or a scrub job. |
| **P3-8** bus-wait goroutine leak | Add `Bus.Close()` / quit select. |
| **P3-13/14/15** API hygiene, dropped cmd, fuzzy runes | Small cleanups; batch with the next TUI slice. |
| **P3-20..30** | Lint fmt, installer edge cases, repo hygiene (tracked ELF), updater JSON/`Atoi`, etc. — batch before 2.7 packaging. |

## Notes / corrections to the review

- The review's **"P1-2 revert"** evidence was correct: `Journal.Revert` rewinds
  all entities after `toRev`; the old per-loadout surface lied. **Resolved:**
  `journal revert <rev> --yes` is the explicit global verb (D23).
- The review's **"P1-6 launch"** arithmetic was right: the three "live sessions"
  were only minutes apart. The sync evidence is unaffected. **Resolved
  2026-10-17:** the hardened gate re-ran live on NMS with a 152 s tracked
  session (50/50; `docs/g1-session-20261017-204150-275850.md`).
- The **"81.5% executor coverage"** backlog claim should state its
  `-coverpkg` methodology (the review's 27.3% package-local figure is the
  honest default). Not changed in this slice.
- **`make lint`** now fails when golangci-lint is absent. That is intentional
  (the old fallback both lied and swallowed failures); CI installs it.

## Next slice

1. **P1-5 Proton live check** — the second-terminal apply-while-running test
   from `Work/02-Plan/07-G1-Live-Rerun.md` (test gap #8); NMS is already
   installed and the gate's launch step is the natural window.
2. Command registry (palette/hints/keymap) + D-UI-3 status segments.
3. Remaining P2s: CJK columns, toast expiry, palette command completeness.
4. Then 2.3 jobs bridge, 2.5 Library v1, 2.6 flock/socket, 2.7 packaging.

Resolved 2026-10-17: global revert verb (D23), manage auto-adopt (D24),
doc-18 dialogs + keymap amendment (D25), applied-rollback doc/test (D26),
gate provenance + failure cleanup (P2-20/P2-23), **live G1 launch re-run on
NMS (P1-6: 50/50, 152 s tracked session)**.