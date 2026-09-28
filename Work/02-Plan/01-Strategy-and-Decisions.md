# Plan 01 — Strategy & Decision Records

> Companion to [`00-Executive-Summary.md`](../00-Executive-Summary.md). Each decision lists options considered, the choice, and rationale grounded in the analyses.

## Overall strategy: **Re-host, don't rewrite**

The analyses establish that Apocrypha's GUI is a thin Avalonia layer over an already-headless, well-tested service core (~85–90% reuse). The strategy is therefore:

1. **Keep the core untouched** (Sdk, Abstractions, DataModel, Backend, Library, Collections, Networking, Games) — it is guarded by a strong headless test suite and a schema-fingerprint failsafe.
2. **Cut the four known core→GUI dependency leaks** and **extract leaked ViewModel business logic** into headless services, in the *existing* repo first (so the GUI keeps working and the tests keep guarding us).
3. **Seed a new repo** (`Apocrypha.TUI`) from Apocrypha's git history with Avalonia projects removed, and build the TUI host + screens there against the same DI surface the GUI used.
4. **Ship incrementally**: each phase ends with a usable, test-passing build.

---

## D1 — Repo strategy: seeded fork with upstream remote

**Options:**
- A) Develop the TUI inside the existing Apocrypha repo as another exe. — Rejected: user wants a separate app repo; also mixes a large GUI-strip with ongoing GUI development.
- B) Fresh repo, new code, reference Apocrypha as NuGet/submodule. — Rejected: the core isn't packaged (central-package-managed monorepo, `IsPackable=false`); submodule builds are painful; and we *want* to modify the core (extractions, leak cuts).
- C) **Seed `Apocrypha.TUI` from Apocrypha's git history** (clone → new origin → keep `upstream` remote), strip Avalonia projects on a dedicated commit, evolve independently; cherry-pick core fixes from upstream as needed. — **Chosen.**

**Why C:** preserves provenance/blame (GPL-3.0 fork-of-a-fork lineage stays clean), gives an immediately buildable+tested starting point, and keeps a path to pull upstream core fixes. The two repos share ancestry, so cherry-picks apply cleanly for core-only changes.

**Execution notes:**
- Seed point = the commit where Phase 0 (decoupling + extractions) lands in Apocrypha, so the TUI repo starts with clean layering.
- Remove on the strip commit: `Apocrypha.App` (partially — see D3), `Apocrypha.App.UI`, `Apocrypha.UI`, `Apocrypha.UI.Sdk`, `Apocrypha.Themes.NexusFluentDark`, `Games.FOMOD.UI`, `Games.AdvancedInstaller.UI`, `tests/Apocrypha.UI.Tests`, `Games.*.UI.Tests`, plus Avalonia/SkiaSharp/TreeDataGrid/ReactiveUI-Fody/LiveCharts/Markdown.Avalonia package entries.
- Relocate before deleting: the data providers stranded in App.UI (`ILibraryDataProvider`/`ILoadoutDataProvider`/`IDownloadsDataProvider`/`ILoadOrderDataProvider`, `CollectionDataProvider` — `App.UI/Services.cs:307-324`), `ExperimentalSettings` (lives in App.UI), `AddDiagnosticWriter` (used by the test framework), localization strings needed by core (`Language.Downloads_UnknownDownload`).

## D2 — TUI stack: Terminal.Gui v2 (shell) + Spectre.Console (one-shot output)

**Options evaluated:**
- A) **Spectre.Console only** (already a dependency, v0.51.1): superb for one-shot rendered output (tables, live progress, prompts) — and the repo already renders all ~40 verbs through it. But it is *write-oriented*: no widget model, no focus/input routing, no persistent screen state. Building a 19-screen interactive app on `Live` displays means hand-rolling a UI framework.
- B) **Terminal.Gui v2** (tui-cs, MIT, v2.0 released; ~11k stars; actively maintained — verified Sep 2026): full widget toolkit — TableView/TreeView (infinite-scale w/ sorting/filtering), Wizard (multi-step flows = FOMOD installer), Dialog/MessageBox, file & directory browsers, text editor with clipboard/undo, menus, TrueColor, keyboard+mouse, theming, in-line *or* full-screen modes. Its own docs position it for exactly this app shape.
- C) Roll our own ANSI renderer. — Rejected: months of undifferentiated work.

**Decision: B + keep A where it already works.** The two are complementary by design (Spectre = output widgets; Terminal.Gui = interactive app shell). Concretely:
- **Interactive TUI** (the default `apocrypha` experience): Terminal.Gui v2, pinned to an exact minor version, wrapped behind thin app-shell abstractions (screen/dialog interfaces) so the toolkit stays swappable.
- **One-shot verbs** (`apocrypha <verb> …`, protocol invocations, pipes): unchanged — existing `IRenderer`/Spectre path. A TUI screen can also *embed* verb execution by pointing verbs at a Terminal.Gui-backed `IRenderer` later (optional, non-blocking).
- Rationale bonuses: MIT license compatible with GPL-3.0 app; runs on the same .NET 9; no Avalonia/Skia needed at runtime → dramatically smaller, faster-starting binary — which is the point of the exercise.

## D3 — Hosting model: TUI runs **in-process as the Main process**

**Options:**
- A) TUI as slim client over the existing TCP render-proxy. — Rejected: the proxy protocol is output-only with a one-shot argv handshake; no keystroke forwarding, no push subscriptions, no screen state (`ConsoleToRendererAdapter` hard-codes `IsInputRedirected=true`; Analysis 06 §6). Extending it to full duplex is significant protocol work for zero functional gain.
- B) **TUI as Main**: the new exe composes the full headless service graph (`AddApp` minus the 4 GUI registrations), runs migrations, starts `CliServer`, then runs the Terminal.Gui loop in-process. — **Chosen.**

**Why B:** it is exactly how Avalonia hosts today (`Program.cs:154-159` → `Startup.Main(services, [])`), so every behavior is proven: single-instance SyncFile arbitration, client-spawns-main bootstrap, `nxm://`/`ror2mm://` second-process handoff, heartbeat-kill of hung mains, EventBus `CliMessages` all keep working **unchanged** — the GUI's MainWindowViewModel toast logic just gets a TUI equivalent subscribing to the same bus. The empty `src/Apocrypha.Cli` project slot is the natural home for the new exe (rename/repurpose or replace with `Apocrypha.Tui`).

**Consequences to manage:**
- Protocol registration (`.desktop` file) must point at the TUI exe — the AppImage/desktop-entry naming changes (`io.github.jeagermeister.apocrypha.desktop`). Decision: **the TUI becomes the registered handler**; if the GUI app is still installed, last-registered wins via `xdg-settings` (both apps self-register at startup — document the interaction; consider a distinct AppId suffix if side-by-side installs must coexist — flagged as open question Q1 in [`04-Risks.md`](04-Risks.md)).
- Datastore sharing: both apps use `$XDG_DATA_HOME/Apocrypha/DataModel`. Same schema ⇒ compatible; but **only one Main may hold RocksDB** — SyncFile arbitration already guarantees this. GUI and TUI can hand off Main-ship to each other.

## D4 — Core consumption: DI-first, verbs as reference implementations

The TUI never reimplements business logic. It resolves the same services the GUI resolved (`ILoadoutManager`, `ISynchronizerService`, `ILibraryService`, `IDownloadsService`, `CollectionDownloader`, `CollectionCreator`, `IToolManager`, `IJobMonitor`, `IGameRegistry`, `IDiagnosticManager`, `ISettingsManager`, `ILoginManager`, `UndoService`, `IModUpdateService`). The ~40 existing verbs are treated as **executable specifications** — each TUI screen's action calls the same service methods the corresponding verb calls (file cites in Analyses 02/06).

New rule enforced by CI in the TUI repo: **no MnemonicDB transaction (`TxFunc`) or domain logic inside a screen/view class** — screens call services only. The Phase-0 extractions create the services that make this possible.

## D5 — Data compatibility: same datastore, same schema, fingerprint tests are hard gates

- The TUI reads/writes the **existing** user datastore (loadouts, library, tokens, settings) with no migration. Users of the GUI can switch to the TUI and back.
- `SchemaFailsafes` fingerprint test + legacy-DB migration tests stay in the suite and gate every PR. Model renames are forbidden outside proper migrations (ENGINEERING-NOTES hard constraint).
- Orphaned GUI-only persisted data (workspace/window layout `[JsonName("NexusMods.App.UI...")]` records, TreeDataGrid sort settings) is left inert — do not delete user datoms; document as reclaimable via GC-adjacent cleanup later if ever needed.
- Settings JSON/MnemonicDB backends unchanged; TUI settings screen edits the same `ISettingsManager.Configs` metadata (3 container types → 3 widgets).

## D6 — Decoupling before stripping (Phase 0 in the Apocrypha repo)

Order matters: extractions happen **while the GUI still exists and its tests still run**, so behavior is preserved by construction (the GUI is refactored to call the new services; existing UI tests + new service tests both pass). Then the strip commit in the new repo is mechanical.

The four compile-time leaks (Library→App.UI string; Backend→UI.Sdk icons; RedEngine→UI.Sdk stale ref; TestFramework→App.UI diagnostic writer) are ≤1-day fixes each, individually test-guarded.

The extraction set (full ranked list in Analysis 03 §d): `IModUpdateWorkflow` (from LibraryViewModel), collection publish/toggle/uninstall service (from LoadoutViewModel), `RequiredDependencyEnabler` relocation, `IGameManagementWorkflow` (from MyGamesViewModel), conflict/order query service (from FileConflictsViewModel), library delete-safety + duplicate services, `LoadoutItemGroupHelpers`, collection delete rules, shared visible-loadouts query, data providers relocation, text-editor save service, manual-download verify service.

## D7 — Feature parity scope (what the TUI ships, defers, drops)

**Ship (phases 2–5):** game detection/management, loadout CRUD + apply/launch, library browse/install (incl. terminal FOMOD wizard), download manager w/ pause-resume-cancel, collection install wizard (required/optional, manual-download fallback), nxm://+ror2mm:// links, Nexus/GOG OAuth in terminal (print-URL + paste-callback + API-key path), Steam QR login (already ASCII), mod updates, load order + file-conflict resolution (key-based moves), diagnostics (PlainText writer), settings editor, external-changes review, undo/revisions, apply-diff preview.

**Defer (post-v0.1, explicit):** Advanced Installer terminal handler (`IAdvancedInstallerHandler` two-pane mapping — headless fallback returns `NotSupported` gracefully until then); collection *publishing* (read/install first); text editor (v0.1 can shell out to `$EDITOR` against an extracted temp file + re-ingest via the existing save logic); in-terminal image preview of FOMOD options (kitty/sixel); Windows support (matches upstream's Linux-only posture).

**Drop (never):** workspace/panel/tab grid, all artwork/image pipelines, themes/animations, drag-drop (→ move keys — `MoveItemDelta`/`MoveItems` APIs exist), toast styling (→ status line + `Ctrl+L` message log), dev/debug pages (→ keep `heartbeat`-style dev verbs), multi-window.

## D8 — Testing strategy

1. **Inherit** the headless suites unchanged (synchronizer, datamodel, schema, games, networking-offline, GC, jobs). They are the regression net for everything the TUI drives.
2. **Port** the `AVerbTest` + Spectre `TestConsole` + Verify snapshot pattern for verbs (works as-is).
3. **Add** a host-composition smoke test replacing what UI.Tests incidentally covered (`AddApp`-equivalent resolves; TypeFinder-completeness analog; migrations run on in-memory DB).
4. **Add** TUI-level tests using Terminal.Gui's fake driver (headless UI automation) for critical screens: navigation, dialog primitive, FOMOD wizard walk-through with `PresetGuidedInstaller`-style canned input.
5. **Add** the missing perf baseline (repo TODO item 27) *before* v0.1: timing harness over a real-size datastore for loadout switch / apply / install-extract.
6. Keep CI topology (Gitea authoritative, GitHub mirror+releases), the `RequiresNetworking!=True&FlakeyTest!=True` filter, and the "verify tests actually ran" guards.

## D9 — Packaging & release

- Reuse the PupNet pipeline shape: AppImage + zip artifacts, `INSTALLATION_METHOD_*` defines, `libfuse2`, AppStream metadata generation. New AppId/desktop-entry for the TUI; self-update via the same GitHub-releases checker (asset suffix `.AppImage`).
- Self-contained single-file publish (no .NET dependency), matching the GUI's promise — minus ~200 MB of Avalonia/Skia payload.
- Versioning: start at v0.1.0-alpha; changelog discipline inherited.

---

## Open questions (to resolve during Phase 0/1)

- **Q1:** Side-by-side installs — should the TUI use a distinct AppId/desktop-entry (coexist with GUI, separate protocol handler) or replace it? (Recommendation: distinct id `…apocrypha.tui` initially; converge later.)
- **Q2:** Keep the GUI repo alive in parallel long-term, or sunset it once the TUI hits parity? Affects how long we maintain cherry-pick flow.
- **Q3:** Terminal.Gui exact version pin — evaluate v2.0 stable API surface with a spike before Phase 2 (see Backlog 1.4).
- **Q4:** In-terminal images (FOMOD option previews): drop forever or kitty/sixel behind a capability check? (Recommendation: drop for v0.1; revisit — text descriptions are part of the FOMOD contract and sufficient.)
