# TES4 parser cross-validation against Mutagen

## Purpose

`internal/games/bethesda` parses TES4 plugin headers in Go. The C# reference
has no parser of its own. It reads plugins through Mutagen.Bethesda, so no
first-party byte layout exists to copy. The byte layouts in the port come
from public format sources (cited in `internal/games/bethesda/plugin.go`).

This procedure proves the port against real plugin bytes. It compares the Go
parser with the Mutagen parse table that the C# tests checked in. Run it once
per parser change that touches the byte layout.

## The vector

- Mod: "Honeystrand Grove is an Actual Grove" — Nexus Skyrim SE mod 158433,
  file 662320. This is the C#'s own test mod.
- Plugin in the archive: `Honeystrand Grove is an Actual Grove.esp`
- Golden: `tests/Games/Apocrypha.Games.TestFramework/LibraryArchiveInstallerTests.CanReadPluginData_name=NAME_modId=Honeystrand Grove is an Actual Grove.verified.md`
  in [Apocrypha](https://github.com/Jeagermeister/Apocrypha) (the C# checkout).

The golden table pins five master references in this exact order, all of
ModType `Master`:

| # | Master |
|---|---|
| 0 | Skyrim.esm |
| 1 | Update.esm |
| 2 | Dawnguard.esm |
| 3 | HearthFires.esm |
| 4 | Dragonborn.esm |

The same values are hardcoded in
`internal/games/bethesda/crossvalidation_test.go` (`honeystrandMasters`).

## Steps

1. Download the mod. With Apocrypha running, use "Mod Manager Download" on
   the Nexus page, or open
   `nxm://skyrimspecialedition/mods/158433/files/662320`. A manual browser
   download works the same.
2. Extract `Honeystrand Grove is an Actual Grove.esp` from the downloaded
   archive to a work directory.
3. Run the cross-validation:

   ```sh
   APOCRYPHA_PLUGIN_CROSSVALIDATE="/path/to/Honeystrand Grove is an Actual Grove.esp" \
     go test ./internal/games/bethesda -run TestLiveMutagenCrossValidation -v
   ```

4. Check the result. The test passes when the parser finds the five masters
   in the golden order and classifies each as `Master`. The log line shows
   the full parsed header (kind, HEDR fields, author, master count).

## Expected result

```
--- PASS: TestLiveMutagenCrossValidation
```

A failure means the port and Mutagen disagree. Fix the parser before any
other parser change. Then record the outcome (date, commit, PASS or issue)
in the table below.

## Runs

| Date | Commit | Result |
|---|---|---|
| not yet run | | pending the first Honeystrand download |
