# Analysis 06 — Existing CLI & Interprocess Layer

> **Status (2026-09-27, Go-rewrite revision):** largely **superseded** — the Go app replaces the verb/SyncFile/TCP-render-proxy machinery with cobra debug verbs + flock/unix-socket handoff (Plan D11). Retained as (a) the inventory of user-facing operations the Go app must cover and (b) documentation of protocol-link behavior that must be preserved 1:1.

> Source: [Apocrypha](https://github.com/Jeagermeister/Apocrypha). Paths relative to repo root.
> Bottom line up front: **no standalone CLI exe exists** — the CLI is a verb system embedded in the main app process, reachable three ways: in-process (`as-main <verb>`), second-process → loopback-TCP proxy, and OS protocol links (`nxm://`, `ror2mm://`). ~55–65% of TUI plumbing exists; the command/business side is near-complete, the interactive-rendering side near-absent.

## 1. Verb framework (lives in `Sdk`, not `App.Cli`)

- Attributes `[Verb(name, description)]`, `[Option(short, long, help, isOptional)]`, `[Injected]`: `Sdk/ProxyConsole/Attributes/{Verb,Option,Injected}.cs`.
- `services.AddVerb(() => MethodGroup)` — expression-tree reflection, validates `Task<int>` return, registers `VerbDefinition` singleton (`Sdk/ProxyConsole/ServiceExtensions.cs:17-67`); `AddModule(name, desc)` for nested command groups (`:72-88`); `AddOptionParser<T>` (`:93-127`, interface `IOptionParser.cs`).
- `CommandLineConfigurator` (`SingleProcess/CommandLineConfigurator.cs:46-118`) converts DI-registered verbs/modules into a **System.CommandLine** tree (verb names with spaces → nested commands); `[Injected]` params resolved from DI via binding-context middleware (`RunAsync :173-197`); `[Option]` params via `IOptionParser<T>` (`MakeOption<T> :120-135`). Invocation: reflection (`SingleProcess/CommandHandler.cs:23-43`).
- **All output goes through `IRenderer`** (`Sdk/ProxyConsole/IRenderer.cs` — `RenderAsync(IRenderable)` + `ClearAsync()`), never `Console.Out`. Verbs are renderer-agnostic — the key TUI-relevant design.

## 2. `App.Cli` — internal protocol layer (13 files, all read)

| File | Role |
|---|---|
| `CliMessages.cs` | EventBus messages CLI→UI: CollectionAdd{Started,Succeeded,Failed}, ModDownload{Started,Succeeded,Failed}, ModpackDownloadStarted, TestProtocolRegistration; `IFailureReason` union (NotLoggedIn, AlreadyExists, AlreadyInProgress, GameNotManaged, Unknown) |
| `ProtocolVerbs.cs` | Only 3 verbs here: `associate-nxm (:24)`, `associate-ror2mm (:31)`, `protocol-invoke -u <url> (:38)` — dispatches a URI to the first matching `IIpcProtocolHandler` |
| `Services.cs` | `AddCLI()`: 9 option parsers (`:27-35`), both IPC handlers (`:38-39`), `UriSchemeRegistration` hosted service (`:42`), protocol verbs (`:44`) |
| `Types/IIpcProtocolHandler.cs` | Protocol, IsEnabled (settings-gated), Handle(url, token) |
| `Types/IDownloadProtocolHandler.cs` | **Dead code** — zero implementors repo-wide |
| `Types/IpcHandlers/NxmIpcProtocolHandler.cs` | `nxm://`: OAuth callback → `OAuth.AddUrl`; GOG auth → `IClient.AuthUrl`; protocol self-test → EventBus; `NXMModUrl` → dedupe + managed-game check + `CreateDownloadJob` + `AddDownload` (`:152-208`); `NXMCollectionUrl` → download + `GetOrAddCollectionRevision` (`:94-150`). Progress via `CliMessages` on `IEventBus` |
| `Types/IpcHandlers/Ror2mmIpcProtocolHandler.cs` | Thunderstore one-click: settings-gated (`:48`), full dependency closure, 8-wide parallel downloads (`:27`), static in-flight dedupe (`:35-42`) |
| `UriSchemeRegistration.cs` | BackgroundService registering every enabled handler via `IOSInterop.RegisterUriSchemeHandler` at startup |
| `OptionParsers/*` | path / game (by name or Nexus id) / loadout (hex EntityId, `LoadoutId:<hex>`, `<Game>/<ShortName>`, unique name — throws on ambiguity `LoadoutParser.cs:61-74`) / glob matcher / tool |

## 3. The ~40 user-facing verbs (spread across projects, one shared command tree)

- `DataModel/CommandLine/Verbs/LoadoutManagementVerbs.cs` — `loadouts manage|list|delete-orphaned`; `loadout install|synchronize|revert|revisions|version set|backup-game-files|reindex`; `loadout group(s) list`; `loadout group items delete`
- `DataModel/CommandLine/Verbs/ImportExport.cs` — `datamodel export`, `datamodel ui`; `ToolVerbs.cs` — `list-tools`, `run-tool`
- `Collections/Verbs.cs` — `install-collection`, `collection-repair-plugin-state`, `collection-seed-load-order`, `library-extract-file`, `loadout-group-delete`, `loadout-group-set-enabled`
- `Networking.NexusWebApi/{LoginVerbs,NexusApiVerbs}.cs` — `nexus-login`, `nexus-logout`, `nexus-api-key`, `nexus verify`, `nexus download-links`
- `Networking.Steam/CLI/Verbs.cs` — `steam login|recognize-game|local-index|app index`; `Networking.GOG/CLI/Verbs.cs` — `gog login`, `gog app index`; `Networking.EpicGameStore/IndexEpicGame.cs` — `egs app hash|index`; `Networking.Thunderstore/CLI/Verbs.cs` — `thunderstore resolve|download`; `Networking.ModIo/CLI/Verbs.cs` — `modio set-api-key|download`
- `Backend/FileExtractor/Verbs.cs` — `extract-archive`; `Games.FileHashes/Verbs.cs` — `game-hashes-db build|update`
- `App/Commandline/{StatusVerbs,CleanupVerbs}.cs` — `heartbeat` (liveness), `uninstall-app`

## 4. `src/Apocrypha.Cli` — **empty placeholder**

5-line csproj, single ref to Sdk, **zero .cs files**, in the solution (`Apocrypha.sln:222`), referenced by nothing. A scaffolded-but-never-written project — the intended home of a standalone CLI/TUI executable, and the natural landing spot for the new TUI host.

## 5. `Abstractions.Cli` — renderer-agnostic helpers (no Spectre here)

Refs only Sdk; targets the abstract `IRenderer`:
- `Renderable.cs` — `Text`/`TextLine` factories.
- `RendererExtensions.cs` — `Table(columns, rows)` / `Table<T:ITuple>` (tuple→table reflection `:18-64`), `Error`, `WithProgress()` (Start/StopProgress bracket `:89-102`), `StartProgressTask(text, maxValue)` (`:178-183`), `WithProgress` over enumerables (`:188-214`). ⚠ Stub at `:144-148` (`WithProgress<T>(token, fn)` unimplemented).
- `ProgressTask.cs` — `IAsyncDisposable` handle keyed by Guid; SetProgress/IncrementProgress emit `UpdateTask` renderables; dispose emits `DeleteProgressTask`.

**How progress renders today:** renderable stream (`StartProgress`, `CreateProgressTask`, `UpdateTask`, `DeleteProgressTask`, `StopProgress` — MemoryPack records in `Sdk/ProxyConsole/Renderable/`) consumed by `SpectreRenderer` (`ProxyConsole/SpectreRenderer.cs`): `StartProgress` opens a Spectre `Progress()` live display (Spinner/Percentage/ProgressBar/RemainingTime/TaskDescription columns `:113-127`) fed by an unbounded `Channel<IRenderable>`; tasks tracked in `Dictionary<Guid, ProgressTask>` (`:129-153`). **Spectre.Console v0.51.1 is the rendering library, isolated behind `IRenderer`.**

Consumers of Abstractions.Cli: DataModel, App.Cli, Games.FileHashes, all Networking.* projects.

## 6. SingleProcess + ProxyConsole — single-instance architecture

### Discovery: memory-mapped sync file
`SyncFile.cs` wraps `MultiProcessSharedArray` (8 ulongs at `CliSettings.SyncFile`); slot 0 packs `(PID<<32)|TCP-port` (`:35-66`); claimed via inter-process CAS (`TrySetMain`); stale detection via `Process.GetProcessById`. `MultiprocessSharedArray.cs` = `MemoryMappedFile` + unsafe `Interlocked.CompareExchange` (`:107-130`). Location: Linux `$XDG_RUNTIME_DIR` (`CliSettings.cs:33-46`). Same file holds the `StartCliBackend` toggle.

### Transport: loopback TCP
Server `CliServer.cs` — `TcpListener(IPAddress.Loopback, 0)` ephemeral (`:64`), Nagle off, task-per-client (`:79-104`). ⚠ `IHostedService.StartAsync` is a **no-op** (`:126`); started explicitly via `StartCliServerAsync()` after DB migrations (`Program.cs:131-133`). CAS failure → `SingleProcessLockException`. Client `CliClient.cs` — reads (Process, Port) from SyncFile; `NoMainProcessStarted` if absent; connects and hands the stream to `ClientRendererAdaptor` + local `SpectreRenderer(AnsiConsole.Console)`.

### Wire protocol: length-prefixed MemoryPack, render-proxy pattern
Messages `ProxyConsole/Messages/IMessage.cs`: union of `ProgramArgumentsRequest`, `ProgramArgumentsResponse(string[])`, `Render(IRenderable)`, `Clear`, `Acknowledge`. Framing `Serializer.cs:80-124` (uint32 length + payload). Polymorphic `IRenderable` serialization via `DynamicUnionFormatter` built from DI-registered `IRenderableDefinition`s ordered by Guid (`:35-44`) — **both processes must register matching definitions** (`AddDefaultRenderers()` = Text + Table; Guids `718E119C-…`, `2148B17A-…`). Flow per invocation (`CliServer.HandleClientAsync :109-123`): server sends `ProgramArgumentsRequest` via `ProxiedRenderer`; client replies with **its own argv** then replays every received `Render`/`Clear` into its local Spectre renderer (`ClientRendererAdaptor.cs:40-73`); server runs `CommandLineConfigurator.RunAsync(args, proxiedRenderer, token)`. **The verb executes in the main process; only output travels.** Link quirk: `RunLink (:137-164)` bypasses System.CommandLine for a single absolute-URI arg.

### Second-invocation lifecycle
1. OS launches app with link as single arg (Windows ProgID `"<exe>" "%1"` — `Backend/OS/WindowsInterop.Protocol.cs:100-113`; Linux `.desktop Exec=… %u` w/ `MimeType=x-scheme-handler/nxm;x-scheme-handler/ror2mm` — `App/io.github.jeagermeister.apocrypha.desktop:11-14`, written by `LinuxInterop.Protocol.cs:134-185`).
2. `StartupMode.Parse`: non-`as-main` → slim client host (`App/Services.cs:112-127`).
3. `Program.RunCliTaskRemotely (:231-276)`: on `NoMainProcessStarted` the client **spawns the main process itself**, polls SyncFile every 100 ms (≤60 s), retries.
4. Main handles the link, publishes `CliMessages`; GUI reacts with toasts/navigation (`MainWindowViewModel.cs:142-290`).
5. Anti-hang: `heartbeat` verb w/ 6 s timeout → kill process tree (`Program.cs:185-229`).

### Could a TUI reuse this?
- **Reuse as-is:** discovery, transport, framing, client-spawns-main bootstrap. A TUI exe could be exactly today's "client" role.
- **Fundamental limitation:** the proxy protocol is **output-only + one-shot argv handshake** — no stdin/keystroke forwarding, no request/response RPC, no server-push subscriptions, no screen-state model. `ConsoleToRendererAdapter` hard-codes `IsInputRedirected = true` (`:7-14`) and sync-over-async `.Wait()` (`:16-24`). An interactive TUI **cannot** run over this protocol unmodified. Two paths:
  1. Extend the union (input events + subscribe/push channel; `CliMessages` EventBus is the natural payload source) — moderate work; MemoryPack union tags make it additive but both sides must ship matching definitions.
  2. **Run the TUI as the Main process** (like Avalonia does via `Startup.Main(services, [])`): in-process TUI against DI services; CLI clients (link handlers, `as-main` verbs) keep working unchanged. **Lower friction — recommended.** The empty `src/Apocrypha.Cli` project is the obvious host slot.

## 7. Package usage

Central versions (`Directory.Packages.props`): Spectre.Console **0.51.1** (`:64`) + Spectre.Console.Testing (`:47`); System.CommandLine **2.0.0-beta4.22272.1** (`:90-91`, + NamingConventionBinder declared but unused). PackageReferences: SingleProcess (both), ProxyConsole (Spectre + MemoryPack), App (Spectre). `using System.CommandLine` appears in exactly 3 files (all SingleProcess). ⚠ **System.CommandLine pinned at beta4 API level** (obsolete `Option<T>` ctor in `CommandLineConfigurator.cs:120-135`); upgrading requires rewriting `MakeOption`.

## 8. Startup arg handling (`App/Program.cs`)

Windows console attach (`:43-44`); `StartupMode.Parse` (`:64`; `[]`→main+UI, `as-main`→main CLI-only, `as-main-ui`→all, else→client); heartbeat cleanup (`:76-79`); host start; explicit `CliServer.StartCliServerAsync()` (`:131-133`); dispatch (`:150-170`): main → `RunCliTaskAsMain` (local verbs + `new SpectreRenderer(AnsiConsole.Console)` `:281-288`) and/or Avalonia `Startup.Main`; client → `RunCliTaskRemotely` (`:231-276`). Stale log message at `:286` says "Spectre.Cli" — it's System.CommandLine.

## 9. Verdict — what exists vs what must be built

**Reusable as-is (80–90% of the command layer):**
| Asset | Path |
|---|---|
| Verb framework (attributes, DI, modules, parsers) | `Sdk/ProxyConsole/*` — zero Spectre/System.CommandLine coupling |
| ~40 verb implementations | §3 list — all talk to `IRenderer` only |
| Protocol-link pipeline + `CliMessages` EventBus | `App.Cli/*` — TUI subscribes like `MainWindowViewModel` does |
| Single-instance discovery + TCP + framing + bootstrap | `SingleProcess/*`, `ProxyConsole/Serializer.cs` — incl. hung-process kill |
| Renderer-agnostic output helpers | `Abstractions.Cli/*` |
| Verb test harness (Spectre `TestConsole` + Verify) | `tests/Apocrypha.CLI.Tests/VerbTests/AVerbTest.cs` |
| Empty executable slot | `src/Apocrypha.Cli/` |

**Must be rewritten/extended (interactive side, ~10–20% exists):**
1. Interactive rendering: `SpectreRenderer` supports only Text/Table/progress (`:38-56`, anything else throws NotImplementedException). No input, no live layout, no widgets. Spectre.Console is write-oriented → a real TUI needs Terminal.Gui (or equivalent) behind a frontend abstraction.
2. Proxy protocol one-way — extend it, or (recommended) run the TUI in-process as Main.
3. System.CommandLine beta4 pin — a TUI with its own input loop may not need it; rewrite `MakeOption` to upgrade.
4. Renderable-definition duality (serializer definition + hard-coded SpectreRenderer case; `IRenderToSpectre` exists but is never consumed) — consolidate during rebuild.
5. Drop dead code: `IDownloadProtocolHandler`, the `WithProgress<T>(token, fn)` stub, unused `isUserLogged` in `NxmIpcProtocolHandler.Handle (:70)`.
