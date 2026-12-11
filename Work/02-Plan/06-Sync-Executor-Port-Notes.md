# Sync Executor Port Notes (Phase 1.4/1.5) — working spec for the next session

Status 2026-10-02 night: **1.2 shipped** (`8b55e1a`), **1.3 shipped** (`56430d9`),
**1.5 bookkeeping store landed as WIP** (migration `0003_sync_state.sql` +
`internal/store/syncstate`, fingerprint golden regenerated; store tests land with the
executor). This doc is the distilled design for `internal/sync/executor` +
`internal/sync/scenarios_test.go` — everything below was derived from the C# reference
this session; cites are to [Apocrypha](https://github.com/Jeagermeister/Apocrypha).

## C# spec map (ALoadoutSynchronizer.cs = MAIN)

- `SYNC/` = `src/Apocrypha.Abstractions.Loadouts.Synchronizers/`
- **Synchronize** MAIN:1122-1163: RecoverInterruptedSwitch (:1128) → UpdateLocatorIds →
  swap fast path (:1143-1152: last-synced ≠ target ⇒ sync OUTGOING first (ingest into
  it), then ActivateLoadout(target) — "true A→B diff without the vanilla round-trip",
  comment :1134-1142) → BuildSyncTree (:1155) → GuardAgainstVanishedGameFiles (:1156)
  → ProcessSyncTree (:1157) → RunActions (:1158) → ReprocessOverrides (:1161, deferred —
  pins override hashes that became game files; skip in 1.5, note in backlog).
- **BuildSyncTree** MAIN:222-308: layer 0 game files from hash service (:232-244,
  "one read path, one truth" comment :226-231); layers 1-3 from `WinningFiles` SQL;
  reified delete winner ⇒ `syncTree.Remove(path)` (:279-283); intrinsic ⇒ zero-hash
  SyncNodePart (:294); MergeStates(latest, previous, tree) (:306, impl :311-344).
- **Winner resolution** `src/Apocrypha.DataModel/Synchronizer/Synchronizer.sql`:
  WinningFiles :88-164 — `ROW_NUMBER() PARTITION BY (Loadout, Location, lower(Path))
  ORDER BY Layer DESC, Path DESC` (:158-164, case folded :136-147 — the Fallout 4
  570-duplicate story); within layer 1 WinningLeafLoadoutItem :48-75 — enabled only,
  `ORDER BY coalesce(priority,0) DESC, item.Id DESC` (:66-69; higher priority wins,
  ConflictPriority.cs:10-14).
- **ProcessSyncTree** MAIN:442-462: BuildSignature(disk/prev/loadout hashes;
  archived = `_fileStore.HaveFile(hash)` (:1207-1210); `pathIsIgnored:
  IsIgnoredBackupPath(path)` (:456); SourceItemType) → MapActions (:459-460).
- **RunActions** MAIN:465-567: ONE tx (:468); canonical order = Actions flag bit order
  (ActionsInOrder :1202; Actions.cs:3-8 "order of flags = order of actions"); dispatch
  :474-527; commit bookkeeping :529-547 (LastSyncedLoadout, LastSyncedLoadoutTransaction
  =thisTx, retract SwitchInProgress read from CURRENT db :537-543,
  LastScannedDiskStateTransaction=thisTx); post-commit :549-566 (CleanDirectories
  :125-182 — ancestors-of-remaining-files set, climb from each deletion dir, delete
  highest unused; GC `RunCoalescedAsync(2min)` :563, interval :58, claim-before-run
  GarbageCollectorRunner.cs:35-48).
- **Per action**: BackupFile=ActionBackupNewFiles :1319-1436 (skip if HaveFile :1345;
  5 GB cap :1361-1414 — sort ASC by size, keep smallest under cap, skipped pure
  deletions (Delete∧¬Extract) get DeleteFromDisk REMOVED :1397-1400 + warn :1405-1413;
  pin GameBackedUpFile :1426-1435). IngestFromDisk :988-1068 (Overrides group,
  update-or-create :1015-1052). AdaptLoadout :586-599 (intrinsic-only guard :592,
  `instance.Ingest(diskStream)`). AddReifiedDelete :807-853 (override at path ⇒
  delete-of-delete no-op :829-830 else retract the override :833; else DeletedFile
  Reason="Reified delete" :838-851). DeleteFromDisk :941-979 (retract disk-state datoms
  ONLY when not also Extract :967-977; record folders). ExtractToDisk :855-939
  (CaseCanonicalizer :865-877; `ExtractFiles` from store :885; disk-state upsert with
  mtime RE-READ from the actually-written path :888-916; Unix chmod +x for
  `"" .sh .bin .run .py .pl .php .rb .out .elf` :919-930). WriteIntrinsic :569-584
  (mkdir parent, truncate, Write — NO disk-state touch). Warns :786-805 (log only).
- **SwitchTo = BuildProcessRun** MAIN:1538-1556: MarkSwitchInProgress FIRST, own tx,
  before any disk touch (:1546, :1074-1079); tree built with CURRENT DISK AS BOTH
  latest AND previous (:1548-1549 — nothing signatures as a user edit; everything not
  in target desired gets deleted); guard :1554; RunActions.
- **ResetToVanilla** MAIN:1580-1628: desired = game files only (:1582,:1600-1616);
  MergeStates(diskState, diskState, desired) "fakes no changes on disk" (:1618-1621);
  no-loadout RunActions mode throws on Ingest/Adapt/Reify (:726-752); retracts
  LastSyncedLoadout (:767-771).
- **RecoverInterruptedSwitch** MAIN:1091-1119 (called :1126-1128): no marker ⇒ return;
  marker target deleted ⇒ warn + retract + proceed ("wrong but the only option"
  :1097-1111); else complete via ActivateLoadout(target)=BuildProcessRun (:1113-1118).
- **GuardAgainstVanishedGameFiles** MAIN:1174-1190: no locator ids ⇒ pass; ANY node
  Source==Game ⇒ pass; version UNKNOWN to hashdb ⇒ pass (legit zero game files);
  else THROW "Refusing to synchronize... would delete every vanilla game file"
  (:1185-1189). Not a percentage threshold — an inconsistency check.
- **ExecutableInUse**: typed `ExecutableInUseException`
  (Abstractions.Loadouts/Exceptions/ExecutableInUseException.cs:7-14); probe =
  Windows-only FileShare.None open (SynchronizerService.cs:287-327); thrown BEFORE sync
  (:100).
- **Diff preview** LoadoutToDiskDiff MAIN:1225-1313: BuildSyncTree(lastScanned,
  previous, loadout) + ProcessSyncTree, then map: DoNothing→None; WarnOfUnableToExtract
  →Added; ExtractToDisk→Modified if +Delete else Added (:1260-1270); DeleteFromDisk
  →Removed (hash/size from Disk); IngestFromDisk→None ("already on disk" :1281-1291);
  AddReifiedDelete→SKIP entry (:1292-1296); fallback→None zero-hash (:1297-1307).
  Output FileDiffTree/DiskDiffEntry{Path,Size,Hash,ChangeType∈None|Removed|Modified|
  Added} (Abstractions.Loadouts/Files/Diff/*). Caller inputs: previous = applied state
  if a last-synced loadout exists else lastScanned (SynchronizerService.cs:59-60).
  ShouldSynchronize MAIN:1215-1222 = any node ≠ DoNothing.
- **CaseCanonicalizer** SYNC/CaseCanonicalizer.cs:26-130: Unix only (:41-42); ONLY
  directory segments canonicalized, file name keeps declared casing (:77-80); per-parent
  case-insensitive child listing, ordinal-sorted so pre-existing collisions resolve
  deterministically (first kept, other logged inert :93-109); wanted≠actual ⇒ remap +
  count (:119-124); nothing on disk ⇒ first creator fixes casing (:126-129). Plugs into
  ExtractToDisk ONLY (:865,:875; resolved path reused for mtime read :893-896).
  Safety: casing rewrites can't desync disk state — RelativePath compares
  case-insensitively (:20-24). C# index masks case-variant siblings: IndexGame
  `seenPaths.TryAdd` skips the second spelling (GameLocationsService.cs:50).

## Two filters, not one (FIXES a 1.2 mislabel — land with 1.5)

C# has TWO distinct path filters:
1. **GamePathFilter** = index-time exclusion (IGameLocationsService.cs:33,41-50;
   CreationEngine: `path.InFolder(SavesPath)` where SavesPath = **(Preferences,
   "Saves")** — ACreationEngineSynchronizer.cs:36-37). Since Go indexes only the Game
   root, bethesda's index filter is EMPTY for now (Saves lives in Preferences — matches
   the 1.2 note "saves live in non-Game locations"); keep the seam for when other
   locations get indexed.
2. **IsIgnoredBackupPath** = classification-time only → PathIsIgnored bit
   (MAIN:456). Ignored files ARE indexed and DO enter the tree; the table modulates
   actions (e.g. `Axx_xxx_IL → IngestFromDisk` WITHOUT BackupFile :90 — "don't backup
   BSA"; but `AxB_xxx_IL → BackupFile|IngestFromDisk` :112 — ignored ≠ never backed
   up; the table decides).

**Fix plan** (`internal/sync/indexer/skip.go` + indexer docs + tests + backlog 1.2 note
correction): rename `BethesdaSkip`→`BethesdaIgnoredBackup`, `ModuleSkip`→
`ModuleIgnoredBackup` (executor consumes as `Deps.IsIgnored`); add `ModuleIndexFilter(m)`
(GamePathFilter analog; bethesda ⇒ SkipNone + comment re Preferences-location Saves);
repoint `Options.Skip` docs at GamePathFilter, not IsIgnoredBackupPath.

## Go design (decided tonight — implement as written)

### Packages/files
- `internal/sync/executor/`: `executor.go` (Deps/Executor/Request/Report + entry
  points), `tree.go` (Layer/DesiredFile/NodePart/Node/Tree/BuildTree/resolve winners),
  `actions.go` (per-action impls + CleanDirectories), `canonicalizer.go`, `guard.go`
  (ErrVanishedGameFiles + guard, ErrExecutableInUse + Linux probe), `gc.go` (coalesced
  runner), `diff.go` (ChangeType/DiffEntry/DiffToDisk).
- `internal/sync/doc.go` (package sync = subtree doc; gives scenarios_test.go a legal
  home) + `internal/sync/scenarios_test.go` (package sync — backlog's literal path;
  test-only dir would break `go build ./...`, doc.go fixes that).
- Landed already: migration 0003 + `internal/store/syncstate` (State/markers,
  CommitSync(tx), LoadApplied, overrides CRUD, journal Codec entity `"sync_override"`
  id `"<loadoutID>:<path>"`).

### Core types
```go
type Layer int // LayerGame(0) < LayerMod(1) < LayerOverrides(2) < LayerIntrinsic(3)
type DesiredFile struct {
    Path string; Layer Layer; Priority int; Seq int64 // higher wins (SQL :66-69)
    Hash cas.Hash; Size int64                          // Hash "" for intrinsics (MAIN:294)
    Deleted bool                                        // reified delete (SourceDeleted)
}
// Source DERIVED: Deleted→SourceDeleted; LayerGame→SourceGame;
// LayerIntrinsic→SourceIntrinsic; else SourceLoadout.
type ScanFile struct { Path string; Hash cas.Hash; Size int64; ModTime time.Time }
type NodePart struct { Hash cas.Hash; Size int64; ModTime time.Time } // Exists ⇔ Hash != ""
type Node struct { Path string; Disk, Prev, Loadout NodePart; Source rules.SourceItemType;
                   Signature rules.Signature; Actions rules.Actions }
type Tree struct { nodes map[string]*Node /* keyed lower(path) */; Warnings []string }
func BuildTree(disk, prev []ScanFile, desired []DesiredFile) *Tree // PURE — testable w/o deps
func (e *Executor) ProcessTree(ctx, t *Tree) error // signatures+classify; archived=CAS.Exists
```
Winner resolution (collapses the SQL two-stage, equivalent): per lower(path) pick max
by (Layer, Priority, Seq, Path-raw) desc; Deleted winner ⇒ no loadout part (node
survives via disk/prev merge — C# `Remove` semantics). Intrinsic desired ⇒ node with
Source=SourceIntrinsic, empty loadout part. Duplicate-identical candidates ⇒ keep
winner + Warnings (MAIN:267-276 warn-not-assert). Case-variant scan files folding to
one key ⇒ keep first + warn (C# seenPaths analog).

### Deps / entry points
```go
type Deps struct {
    InstallationID int64; Root string
    CAS *cas.Store; Journal *journal.Journal // composed WITH syncstate.OverrideCodec()
    DiskState *diskstate.Store; SyncState *syncstate.Store
    IndexSkip   indexer.SkipRule            // GamePathFilter analog (index-time)
    IsIgnored   func(rel string) bool       // IsIgnoredBackupPath (classification-time)
    Intrinsics  map[string]IntrinsicFile    // Write/Ingest (IIntrinsicFile.cs:7-23)
    Loadouts    DesiredProvider             // func(ctx, loadoutID) ([]DesiredFile, error)
    MainExecutable string; ProbeInUse func(path string) (bool, error) // default: Linux O_WRONLY→EACCES
    GC func(ctx) error; GCInterval time.Duration // default 2min, claim-before-run
    Concurrency int; MaxBackupSize int64         // default 5 GB (MAIN:48) — injectable for the cap scenario
}
type Request struct { LoadoutID int64; Desired []DesiredFile; VersionKnown bool }
Synchronize(ctx, req) (*Report, error)   // MAIN:1122-1163 full flow
SwitchTo(ctx, req) (*Report, error)      // BuildProcessRun port (marker + prev=disk)
ResetToVanilla(ctx, req) (*Report, error)
DiffToDisk(ctx, req) ([]DiffEntry, error); ShouldSynchronize(ctx, req) (bool, error)
```
`DesiredProvider` exists because swap/recovery need OTHER loadouts' desired state
(C# reads them from the DB via loadoutManager; pre-1.6 the caller provides; scenarios
use a map-backed one). Executor FOLDS persisted sync_overrides (both kinds) into the
requested loadout's desired at LayerOverrides before building — closes the
ingest/reify steady-state loop without 1.6 (C# equivalent: they're Overrides-group
entities in the DB, flowing through WinningFiles).

Synchronize flow: probe exe-in-use → RecoverInterruptedSwitch (marker ⇒ if provider
knows target: SwitchTo(target) first; ErrNoSuchLoadout ⇒ ClearSwitchMarker + proceed)
→ swap fast path (st.LastSyncedLoadoutID ≠ nil ≠ req ⇒ Synchronize(outgoing via
provider) then SwitchTo(req)) → normal: indexer.Index(Root, Previous=disk_state
load, Skip=IndexSkip) → diskstate.SaveReplace + RecordScan → BuildTree(scan,
LoadApplied, desired+overrides) → Guard(tree, VersionKnown) → ProcessTree →
Journal.Revise{ RunActions in canonical bit order; CommitSync(tx, applied rows) } →
post-commit CleanDirectories + coalesced GC.

### applied_state recipe (faithful steady-states)
applied = scan rows keyed lower(path) − DeleteFromDisk-only rows + ExtractToDisk
upserts (declared path, loadout hash/size, mtime RE-STAT from the written
file; row Path keeps DISPLAY casing — map keys fold, rows don't, so the
post-commit disk_state refresh still matches the indexer's incremental
reuse). Intrinsics and ingests touch NOTHING (MAIN:569-599 verified: no
disk-state updates) ⇒ faithful C# steady state falls out: intrinsic written
sync N, discovered by scan N+1 (Axx_xxx_iI ⇒ AdaptLoadout once), then
disk==prev ⇒ AAx_xxx_iI ⇒ WriteIntrinsic every sync (deterministic
regeneration); user edits ⇒ ABx_xxx_iI ⇒ AdaptLoadout. Ingest must be
idempotent — scenario fakes assert this.

## Implementation outcomes (2026-10-03 — scenarios written first per D8)

The first full scenario run caught two REAL executor bugs (the discipline
paying for itself):
1. **CAS pinning deadlocked the journal tx** — AddRef used a second
   connection while the revision held SQLite's single write lock →
   `cas.AddRefTx` (in-tx) added; pins now commit atomically with the apply.
2. **disk_state went stale after apply** — C# updates DiskStateEntry datoms
   inside the run tx (MAIN:888-916/:967-977), so "last scanned" is
   post-apply truth; the Go split (scan-only disk_state) made DiffToDisk/
   ShouldSynchronize lie about freshly extracted files → the commit now
   also `diskstate.SaveReplaceTx`(post-apply rows) in the same revision.

Scenario-design lessons recorded in test comments:
- WarnOfConflict needs ABC_xxx (ALL unarchived) — with prev/loadout archived
  the table resolves ABC_xXX_iL → BackupFile|IngestFromDisk (user edit wins,
  content is restorable; ActionMapping.cs:212-243). Fabricated via
  fakePriorApply (archive-store-loss model) + unarchived desired hash.
- Reifying the LAST game file legitimately trips the vanished-files guard —
  the C# suite runs against a whole stubbed game tree; scenarios need ≥2
  game files.
- ExportTo lands 0600 (CreateTemp) → extract normalizes to 0644/0755 per
  the C# exec-ext list (MAIN:919-930).
- Post-commit GC failure downgrades to a Warning (state is already
  committed; the apply must not fail retroactively).

Delivered: internal/sync/executor (7 files), internal/sync/{doc.go,
fixture_test.go, scenarios_test.go} — 14 scenario tests + 11 goldens
(testdata/scenarios/, GOLDEN_UPDATE=1), executor unit tests (tree/gc/
canonicalizer/guard/diff), syncstate store tests. Suite-wide executor
statement coverage 81.5% (remainder: I/O-failure branches). Deferred to
1.6: ReprocessOverrides (MAIN:657-700), UpdateLocatorIds/GameVersion
(hashdb), loadout-domain adoption of sync_overrides.

### RunActions details (all inside ONE journal.Revise tx)
- BackupFile: batch-collect; skip CAS.Exists; cap logic verbatim (ASC size, smallest
  kept, skipped pure-deletions get DeleteFromDisk stripped + Warning); IngestFile →
  returned hash ≠ node.Disk.Hash ⇒ ERROR "file changed during sync" (hardening over
  C# trust); pin AddRef(hash, "game_backup", installationID).
- IngestFromDisk: tx.Mutate("sync_override", id, PutOverride{KindOverride, disk hash,
  size, created_rev}) — update-or-create falls out of upsert (C# :1015-1052).
- AdaptLoadout: intrinsics[path] missing ⇒ error; Ingest(opened disk file).
- AddReifiedDelete: GetOverride(tx): reified → no-op; override → Mutate-delete;
  none → Mutate-put {KindReifiedDelete, Reason "Reified delete"}.
- DeleteFromDisk: os.Remove (IsNotExist tolerated); track parent dirs; drop applied
  row unless also ExtractToDisk.
- ExtractToDisk: canonicalizer.resolve (dirs only) → MkdirAll → CAS.ExportTo(tmp) →
  os.Rename (atomicity hardening, invisible to semantics) → chmod 0o755 for ext list
  → re-stat → applied upsert.
- WriteIntrinsic: MkdirAll parent; truncate-create; Intrinsics[path].Write.
- Warn*: append Report.Warnings (kinds: conflict / unable-to-extract / backup-cap /
  case-remap).
- Report: counts {BackedUp, Ingested, Adapted, Reified, Deleted, Extracted,
  IntrinsicsWritten}, Warnings, Revision, Elapsed.

### Errors (typed, errors.Is-able)
ErrVanishedGameFiles (guard), ErrExecutableInUse, ErrNoSuchLoadout (provider
contract), ErrUnclassifiable (ProcessTree !ok — hard bug guard, never DoNothing).

## Scenario suite (1.4) — internal/sync/scenarios_test.go, package sync

Fixture: temp game root + db.Open(temp) + cas.Open(temp) + journal.New(db,
OverrideCodec()) + diskstate/syncstate stores + map-backed DesiredProvider + fake
IntrinsicFile (plugins.txt). Helpers: archive(content)→hash (CAS ingest), sync(id),
switchTo(id), reset(), diskContent(rel), mtime(rel), overrides(id), snapshot golden.
**Goldens** (roadmap 1.4: "each scenario is a golden test on a temp game dir"):
`snapshotState()` renders markdown (disk tree w/ 16-char hash prefixes + sizes,
applied_state, disk_state, overrides, sync markers — all sorted) →
`internal/sync/testdata/scenarios/<name>.golden.md`, GOLDEN_UPDATE=1 regen (repo
pattern) + programmatic asserts for the pointed outcomes.

| Scenario | C# source | Key asserts |
|---|---|---|
| ExternalChangesIngest | ExternalChangesTests :68,:108 + SynchronizerIntegrationTests :27 | external file → BackupFile+Ingest; override row; steady re-sync quiet; content change updates SAME override entity id |
| UserEditPreservation | UserEditPreservationTests :26,:69 | deployed mod file edited on disk → edit survives apply (ABB→Ingest→layer-2 override wins); survives owning mod disabled |
| InterruptedSwitchRecovery | InterruptedSwitchRecoveryTests :30,:97 | marker=B + B-half-applied disk; Synchronize(A) ⇒ completes B first, A ends correct, no B-file ingest into A, marker cleared; Synchronize(B) ⇒ completes cleanly |
| CaseVariantConflict | CaseVariantPathConflictTests :38 + CaseCanonicalizerTests :42,:54,:67,:78 | BuildTree: Data/Tex.dds p1 vs data/tex.dds p2 ⇒ ONE node, p2 hash; E2E: extract into existing Plugins/ casing; file-name casing preserved |
| LoadoutSwapAToB | SwappingLoadoutsDoesNotLeakFiles :291, SwitchingLoadoutsDoesNotRewriteSharedFiles :353, SwitchingLoadoutsOverwritesFilesThatDiffer :399 | shared same-content file: mtime UNCHANGED across switch; onlyA removed/onlyB extracted; external ingested into A removed on switch to B, restored on switch back; differing content overwritten |
| ResetToVanilla | MAIN:1580-1628 (+ orphan verified.md CanResetToGameOriginalState) | mod files deleted+backed up, game files intact, last_synced NULL, no ingest of disk edits (prev=disk) |
| VanishedFilesGuard | MAIN:1174-1190 | VersionKnown ∧ zero game-layer desired ⇒ ErrVanishedGameFiles, zero disk/journal changes |
| ExecutableInUse | SynchronizerService.cs:287-327 | injected probe true ⇒ ErrExecutableInUse before anything runs |
| DeletedFileReification | DeletedFilesStayDeletedWhenModIsReenabled :435 + xAA_xXX_iG | rm game file → sync ⇒ reified_delete row, file STAYS deleted; next sync steady (delete wins layer 2 ⇒ xAx_iG DoNothing) |
| EmptyDirCleanup | SynchronizerUnitTests :24,:50 | nested a/b/c removed when last file goes; non-empty parent kept |
| IntrinsicPlugins | MAIN:569-599 + table rows | missing ⇒ WriteIntrinsic; edited on disk ⇒ AdaptLoadout (fake records); steady ⇒ Adapt each sync (faithful) |
| BackupCapDowngrade | MAIN:1361-1414 | MaxBackupSize=10B injected: smallest kept; pure-deletion of skipped file DOWNGRADED (stays on disk) + warning |

## Remaining checklist for tomorrow

*(2026-10-03: items 1-5 DONE — commits 1be5b6c (1.4+1.5) and 865948f
(1.5b case-mismatch review fix). Item 6's deferrals stand. The 1.6 API
decisions were owner-approved and recorded as D16; this doc remains the
cite map for executor maintenance.)*

1. [x] skip.go two-filter fix (renames + ModuleIndexFilter + indexer docs + test
       updates + backlog 1.2 note correction)
2. [x] executor package (7 files per design above) + syncstate store tests
3. [x] internal/sync/doc.go + scenarios_test.go (written scenarios FIRST against the
       API — D8 — then filled in executor logic; single commit "Phase 1.4+1.5" noting
       the authoring order)
4. [x] goldens + GOLDEN_UPDATE plumbing; -race; full suite; coverage sanity (81.5%)
5. [x] backlog 1.4/1.5 completion notes (+ ReprocessOverrides deferral note → 1.6);
       commit(s)
6. Known deferrals (document, don't implement): ReprocessOverrides (MAIN:657-700),
   UpdateLocatorIds/GameVersion (hashdb, Phase 3/5.5), real GC hook default (cas.GC
   wiring is fine), loadout-domain adoption of sync_overrides (1.6 — D16: via the
   OverrideStore interface, migration 0005).
