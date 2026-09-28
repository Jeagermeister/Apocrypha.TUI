# Plan 04 — Risk Register (Go Rewrite)

> Likelihood/Impact: L/M/H. The rewrite changes the risk profile fundamentally: the C# test safety net is **not inherited** — it must be re-earned via spec-ported scenarios. Mitigations reference the backlog ([`05-Backlog.md`](05-Backlog.md)).

## Correctness / data safety

**R1 — Synchronizer regressions cause user data loss (the existential risk).** *(M / H)*
The C# synchronizer is A−-graded, ~1,630 lines of dense rule logic with a mass-delete failsafe, earned over years. A fresh Go implementation starts at zero earned trust — and it *deletes and overwrites files in game directories*.
→ **Mitigation (non-negotiable sequence, Phase 1):** port the scenario catalog *before* the executor (1.4); exhaustive rule-table tests (1.3); backup-before-delete through CAS on every destructive action; vanished-files guard ported verbatim; kill -9 recovery matrix (7.2); G1 headless gate on a real game before any TUI touches sync. **Dogfood rule: the author's own game installs run on the Go app from M2, with the C# app kept installed as a fallback until v1.0.**

**R2 — FOMOD engine fidelity across real-world XML quirks.** *(M / M)*
The C# app delegates to the `FomodInstaller` NuGet (community-maintained, handles years of malformed installers). Go has nothing equivalent; subtle divergence = broken installs or wrong choices.
→ **Mitigation:** harvest the C# test fixtures (real FOMOD projects, 0.7); generate golden outputs by running the C# suite once and capturing instruction lists; port the sanitizer theory vectors test-first (4.1); curated dogfood list of 20 popular Skyrim/FO4 FOMODs in Phase 4; preset/defaults mode as escape hatch; XML strictness toggle (lenient parse + warn).

**R3 — Bethesda plugin parsing without Mutagen.** *(M / M)*
Wrong master lists / light-plugin handling → bad diagnostics or bad load order. Not data-destructive (read-only parsing) but credibility-damaging.
→ **Mitigation:** scope limited to TES4 header + MAST + flags (D9); cross-validate parser output against Mutagen (run the C# app's diagnostics on the same plugins, diff results) for ≥20 real mods (4.4); fixtures in testdata.

**R4 — Pure-Go archive readers fail on edge-case archives.** *(M / L)*
`bodgit/sevenzip` is solid but younger than 7-Zip; solid-stream perf quirk documented; rardecode is read-only RAR5.
→ **Mitigation:** bundled `7zz` fallback wired from day one (D7) with automatic retry-on-failure; extract the harvested `TestCasesPacked` corpus in CI (0.6); telemetry-free local warn log to spot recurring failures during dogfooding.

**R5 — Journal/revision model too weak for real undo/diff needs.** *(L / M)*
Clean-break design choice (D5); C# had datom-level `AsOf()` generality we deliberately dropped.
→ **Mitigation:** journal design reviewed against the three concrete features it must serve (revisions list, apply-diff, revert — Analysis 03); schema-fingerprint test; if a gap appears, snapshot-table augmentation is additive (journal stays).

## Ecosystem / dependency

**R6 — Bubble Tea v2 gaps for data-dense screens.** *(M / M)*
v2 is young (stable Feb 2026); no first-class virtualized table for 10k-row libraries; Elm-style state can fight complex focus flows (wizards, overlays).
→ **Mitigation:** Phase 2.1 spike is a hard gate with a recorded decision; custom virtualized table is expected work (widget library, `ui/widgets`); `tview` fallback documented; `teatest` from day one.

**R7 — Steam protobuf/vendor drift.** *(L / M)*
Depotcache manifest format is Valve-internal; SteamKit protos are reverse-engineered and occasionally change.
→ **Mitigation:** vendored protos + captured real manifest fixtures in CI (5.5); local recognition degrades gracefully (game still manageable; vanilla-file protection falls back to backup-everything-touched mode) — same posture as the C# fork's overlay hazard note.

**R8 — Nexus API surface changes / auth quirks.** *(L / M)*
OAuth client `nma` + `nxm://oauth/callback` are fixed server-side constants borrowed from the C# app; Nexus could rotate requirements; GraphQL schema evolves.
→ **Mitigation:** harvested `.graphql` docs regenerate via genqlient (schema-diff visible in PRs); API-key fallback path (3.2) is a full alternative; AUP headers replicated exactly (Application-Name/Version) to stay a good citizen; env-var endpoint overrides like the C# `NMA_*` knobs.

## Delivery / process

**R9 — Effort underestimation on a multi-month solo rewrite.** *(H / M)*
Honest base rate: rewrites routinely take 2–3× the plan. The clean break removes some risk (no format compat) but the spec surface is large (19 pages, 20 flows, ~10 subsystems).
→ **Mitigation:** vertical-slice sequencing puts the demoable MVP at ~week 8–12 (M2), not month 9; every phase is a shippable tag; Wave-2 games and publishing explicitly post-v1.0 (D9, Plan 02 §6); weekly review of the top-3 watch list.

**R10 — Scope creep toward C# GUI parity.** *(M / M)*
The feature inventory (Analysis 03) is seductive; gold-plating kills rewrites.
→ **Mitigation:** G5 parity checklist marks items ✅/deferred/dropped *by decision*; Q5-style deferrals recorded in D-records, not by silence; "would a terminal user miss this?" test for every candidate addition.

**R11 — No inherited tests ⇒ regression net must be built concurrently, never "later".** *(H / M)*
The C# repo's culture (fingerprint guards, "tests actually ran" CI, scenario snapshots) is the reason its core is trustworthy. A Go rewrite without that discipline regresses silently.
→ **Mitigation:** CI from Phase 0.0 (G0 gate); golden-file discipline for sync scenarios, FOMOD outputs, VDF/manifest parses, resolver scenarios; race detector on sync/jobs; coverage floor ratchet (start 60%, +5%/phase).

**R12 — GPL obligations for a source-access port.** *(L / L)*
Developing the Go app while reading GPL-3.0 source makes it a derivative work; also the harvested fixtures/protos carry their own licenses (SteamKit MIT, FOMOD fixtures from the C# repo GPL, 7zz LGPL).
→ **Mitigation:** D2 — GPL-3.0-only with provenance notices; `LICENSES/` + `NOTICES` file listing harvested assets and third-party licenses (0.7); bundled 7zz ships under LGPL terms with source offer.

**R13 — Dual-app protocol-handler collision during transition.** *(M / L)*
Both the C# app and Go app register `nxm://`; last-registered wins; users with both installed get surprising handoffs.
→ **Mitigation:** distinct AppId/desktop entry (D11), registration only on explicit user action or first-run prompt in the TUI, self-test screen (`nxm://protocol-test` analog) to show which app owns the scheme; documented in migration notes.

**R14 — Token/keyring handling on headless Linux.** *(L / M)*
go-keyring needs a desktop secret service; SSH sessions have none.
→ **Mitigation:** Q4 leaning: keyring-when-available with encrypted-SQLite fallback (passphrase or machine-id-derived key — document threat model honestly; parity with C# which stored plaintext in RocksDB).

## Top-3 watch list (review weekly)

1. **R1** (synchronizer safety) — the keystone; G1 must not slip or soften.
2. **R9/R11** (effort + discipline) — vertical slice on schedule; tests land with features, never after.
3. **R2** (FOMOD fidelity) — highest-visibility correctness surface for Bethesda modders; dogfood list from day one of Phase 4.
