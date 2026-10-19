# internal/sync — synchronizer notes

Pipeline: `indexer` (game dir → disk state) → `rules` (pure 3-way-merge decision table)
→ `executor` (tree build, actions, crash markers, failsafes). The synchronizer must never
blind-overwrite a game folder.

- `rules/table.go` is a mechanical transcription of the C# ActionMapping — **do not edit
  by hand**. `TestTableMatchesCSharpEnumeration` proves it against the ported generator.
- The scenario suite (`scenarios_test.go`, goldens in `testdata/scenarios/*.golden.md`)
  is the behavior catalog. Regenerate only after an intended behavior change, and read
  the diff:

```sh
GOLDEN_UPDATE=1 go test ./internal/sync/
```

- Executable-in-use guard (`executor/guard.go`): checks `ETXTBSY` **and** scans
  `/proc/*/maps`, because Wine/Proton load the game `.exe` via mmap and never set the
  deny-write flag. `EACCES` alone is not "in use". Don't simplify either half away (P1-5).
- Keep journal bookkeeping atomic with the actions; filesystem work happens outside any
  open SQLite write transaction.
