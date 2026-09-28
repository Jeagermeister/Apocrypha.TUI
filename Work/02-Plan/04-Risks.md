# Plan 04 — Risk Register

> Likelihood/Impact: L/M/H. Every risk has a concrete mitigation tied to a phase/backlog item.

## Architectural / data

**R1 — MnemonicDB schema drift breaks user data.** *(L / H)*
Persisted entity identities + the fingerprint failsafe mean any accidental model change corrupts or bricks datastores (ENGINEERING-NOTES hard constraint; `SchemaFailsafes.cs`).
→ **Mitigation:** D5 forbids model changes outside migrations; fingerprint + legacy-DB tests stay as CI gates from Phase 1 on; extraction work only *adds* services, never touches models.

**R2 — Orphaned GUI-persisted state (workspace layouts, `[JsonName("NexusMods.App.UI...")]` page ids) confuses shared-datastore scenarios.** *(M / L)*
GUI and TUI share `$XDG_DATA_HOME/Apocrypha/DataModel`; GUI-only datoms remain when only the TUI runs (and vice versa).
→ **Mitigation:** leave inert (D5); verify GC doesn't choke on unknown entity types in Phase 1 host smoke tests; document. Never delete user datoms.

**R3 — Terminal.Gui v2 API churn / instability.** *(M / M)*
v2.0 is newly released; breaking changes possible between minors.
→ **Mitigation:** exact-version pin; `Shell/`+`Widgets/` isolation layer (Plan 02 §3) so screens never import the toolkit directly; Phase 1.4 spike validates table/tree/wizard/dialog coverage *before* committing screens.

**R4 — Single-instance arbitration edge cases when GUI and TUI are both installed.** *(M / M)*
Both register the same SyncFile + protocol handlers; client-spawns-main could start the "wrong" app for a link.
→ **Mitigation:** Q1 decision (distinct AppId/desktop entry for TUI during transition); Phase 6.4 clean-VM coexistence test; heartbeat-kill logic already handles hung mains.

**R5 — RocksDB exclusivity:** two Mains can never run simultaneously (GUI open + TUI launched). *(H / L — by design)*
→ **Mitigation:** this is existing behavior (SyncFile CAS → `SingleProcessLockException`); TUI must render a clear "another instance is Main; attach as client or quit it" message instead of a bare exception (Backlog 1.3).

## Extraction / refactor

**R6 — The mod-update engine extraction (0.5) is the hardest single task.** *(M / H)*
1,461-line `LibraryViewModel` with premium/free branching, parallel downloads, multi-collection semantics, retry dialogs — behavior currently verified only through GUI tests that will die.
→ **Mitigation:** characterization tests *before* extraction (record current behavior via service-level fakes); extract incrementally (download loop → replace-linked → cleanup rules → filters), GUI keeps consuming the service at each step; nightly `RequiresNetworking` lane exercises the real API paths.

**R7 — Behavior drift during extraction (subtle rule changes, e.g. collection-required toggle locks, hide-update semantics).** *(M / M)*
→ **Mitigation:** each 0.x item lands behind its own tests; GUI refactored to call services in the same PR (dual verification); Analysis 03 §d is the authoritative inventory — checklist-driven sign-off.

**R8 — Losing `Apocrypha.UI.Tests`'s incidental whole-composition coverage.** *(H / M)*
It is the only suite booting the full `AddApp` graph.
→ **Mitigation:** Phase 1.3 host-composition smoke test (full DI resolve + migrations on in-memory DB + TypeFinder-completeness analog) lands *with* the strip commit, not after.

## Product / UX

**R9 — FOMOD UX degradation without images.** *(M / L)*
Some FOMODs communicate choices primarily via screenshots.
→ **Mitigation:** contract includes Name/Description/HoverText (always rendered); Q4 option: kitty/sixel behind terminal-capability check post-v0.1; measure real-world impact during Phase 3 dogfooding.

**R10 — Advanced Installer gap blocks some manual installs.** *(M / L)*
Until `TuiAdvancedInstallerHandler` exists, unmatched archives return `NotSupported`.
→ **Mitigation:** explicit D7 deferral; surface the reason string + suggest GUI app as fallback during transition; FOMOD + pattern-match installers cover the overwhelming majority.

**R11 — OAuth in pure-headless (SSH) environments.** *(M / M)*
Browser callback requires the `nxm://` desktop registration on the *machine with the browser*.
→ **Mitigation:** paste-callback flow (`OAuth.AddUrl` / `protocol-invoke -u`) is a first-class part of 4.2, plus `NEXUS_API_KEY` non-interactive path. Tested over SSH explicitly.

**R12 — Keyboard-only conflict/load-order management feels worse than drag-drop.** *(M / L)*
→ **Mitigation:** `MoveItemDelta`/`MoveItems` APIs already exist; add multi-select + jump keys (top/bottom/page); command palette for actions. Evaluate in Phase 5 dogfooding.

## Delivery / process

**R13 — No performance baseline to detect regressions.** *(H / M)*
The repo's own audit (TODO item 27): benchmarks never touch loadouts/archives/synchronizer.
→ **Mitigation:** Phase 6.1 timing harness over a real-size datastore *before* release; run once against the GUI build for comparison.

**R14 — Scope creep toward "GUI feature completeness".** *(M / M)*
19 pages × 20 flows is a lot; temptation to gold-plate.
→ **Mitigation:** D7 ship/defer/drop lists are contractual; G5 parity checklist marks deferred items *by decision*, not by silence; v0.1 goal is the daily-driver loop, not 100% parity.

**R15 — Dual-repo maintenance burden (upstream GUI keeps evolving).** *(M / M)*
Core fixes land in Apocrypha while the TUI diverges.
→ **Mitigation:** Phase 0 lands extractions *upstream first* (both apps benefit); `upstream` remote + cherry-pick discipline; Q2 decision on GUI sunset timeline reduces the window.

**R16 — CI silent-skip traps during solution restructuring.** *(L / H)*
Gitea's "verify tests actually ran" guards (trx + TUnit logs) fail loudly when projects are deleted/moved — good, but can stall phases if unnoticed.
→ **Mitigation:** Phase 1.5 adapts workflows in the same PR as the strip; guards stay on (they've caught real incidents before — `ci.yaml:74-80` history).

**R17 — System.CommandLine beta4 pin blocks future upgrades.** *(L / L)*
Obsolete ctor usage in `CommandLineConfigurator`.
→ **Mitigation:** out of scope (Plan 02 §6); isolated to `SingleProcess`; revisit only if a beta4 incompatibility surfaces on newer SDKs.

## Top-3 watch list (review weekly)

1. **R6** (update-engine extraction) — the critical path for Phase 0.
2. **R3** (Terminal.Gui stability) — decide at the 1.4 spike gate; fallback = Spectre `Live`-based reduced shell (fewer widgets, more command-palette) if v2 proves unusable.
3. **R8** (composition coverage) — must land with the strip, not after.
