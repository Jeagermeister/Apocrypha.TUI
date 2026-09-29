# packed.golden.json — Corpus Extraction Golden (backlog 0.6 exit criterion)

`packed.golden.json` is the verified extraction manifest for every fixture in
`packed/*.fomod`. `TestCorpusExtraction` (in `internal/extract/corpus_test.go`)
runs the pure-Go pipeline **Sniff → Open → ExtractAll** over the corpus into a
scratch dir and compares the resulting per-archive file manifests
(`path`, `sha256`, `size`, on-disk `mode` as octal string) against this file.
CI treats a drift here as a regression in `internal/extract`.

## Regenerating

Investigate every diff first — the golden records *correct* behavior, not
current behavior. Then:

```sh
export PATH="$HOME/.local/go/bin:$PATH"
GOLDEN_UPDATE=1 go test ./internal/extract/ -run TestCorpusExtraction -count=1
```

The update path **refuses to write** the golden while cross-validation
(see below) reports mismatches.

## Cross-validation (why this golden is not self-certified)

On every run — check *and* update — the test also extracts each fixture with
the system 7-Zip binary (`7zz`, else `7z`, from PATH) and compares the two
file lists by `path + sha256 + size`. A mismatch fails the test: it is
treated as a bug in the pure-Go readers, never resolved by regenerating.
On-disk modes are exempt from cross-validation (extractor policy, not
content) but are pinned by the golden itself.

When no system 7-Zip binary is present (e.g. minimal CI images), the
cross-validation step is skipped with a log line; the golden comparison still
runs. The `metadata` block records the validation state **at generation
time**: `cross_validator` (binary + version banner), `cross_validated`
(archive names) and `not_cross_validated` (name + honest reason). The
metadata block is informational and is *not* compared in check mode, so a
golden generated on a machine with 7-Zip still passes on machines without.

This golden was generated and fully cross-validated (16/16 archives) against
`/usr/bin/7z` (7-Zip 26.03, x64) on Linux — including the rar fixture, which
this 7z build reads natively.

## Corpus invariants encoded by the test

- Every fixture is a **valid archive**: `Broken-*.fomod` carry broken FOMOD
  *XML* (engine-level errors, Phase 4.2) and `NotAFomod.fomod` is a valid zip
  containing `fomod/notAFomod.png` instead of a ModuleConfig.xml — extraction
  of all 16 must succeed, so no fixture has an `expected_error` entry. The
  schema supports `{"stage": "sniff|open|extract", "type": "…"}` for future
  intentionally-broken containers.
- Format coverage asserted explicitly: `SimpleInstaller.fomod` (zip),
  `SimpleInstaller-7z.fomod` (7z), `SimpleInstaller-rar.fomod` (rar),
  `NestedWithImages.zip.fomod` (zip with deep folder nesting),
  `*-7z.fomod` variants, and case-preservation via
  `ComplexInstallerCaseChanges.7z.fomod`.
- All corpus fixtures were authored on Windows (DOS attributes), so the
  golden pins the documented default policy: files extract `0644`.
