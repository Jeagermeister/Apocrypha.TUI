# NOTICE — Provenance & Lineage

**Apocrypha.TUI** is a terminal-native mod manager written in Go. It is a **spec-driven
port** of [Apocrypha](https://github.com/Jeagermeister/Apocrypha) (C#/.NET, GPL-3.0-only),
itself a hard fork of the archived [Nexus Mods App](https://github.com/Nexus-Mods/NexusMods.App)
(GPL-3.0-only) by Nexus Mods / Black Tree Gaming Ltd.

The Go implementation was developed with full access to the GPL-3.0 source of Apocrypha and
reuses its documented behavior, protocol constants, test fixtures, and data assets. It is
therefore a derivative work and is licensed **GPL-3.0-only** (see `LICENSE`).

No C# source code is included in this repository. Assets harvested from the reference
implementation (test fixtures, GraphQL query documents, schema data) live under `testdata/`
and `assets/`; their provenance and licenses are catalogued in `LICENSES/HARVESTED.md`.

Not affiliated with or endorsed by Nexus Mods / Black Tree Gaming Ltd.
