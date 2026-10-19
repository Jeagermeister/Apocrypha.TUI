# internal/store — persistence notes

## Migrations

- Numbered, embedded, forward-only `.sql` files in `db/migrations/` (`NNNN_name.sql`),
  applied one transaction each by `db/migrate.go`.
- **Never edit a migration that has landed** — add the next number instead.
- A new migration changes the schema fingerprint; regenerate the golden deliberately
  and commit it with the migration:

```sh
GOLDEN_UPDATE=1 go test ./internal/store/db -run TestFingerprintGolden
```

## Journaled vs infrastructure state

- Loadout content is journaled (`journal/`): revisions, diff and revert work only on
  entities with a registered `Codec` (`internal/domain/loadout/codec.go`, wired in
  `internal/app/app.go`). A new journaled entity needs a Codec there.
- Not journaled — infrastructure that revert must not rewind: `syncstate` (sync markers,
  applied-state snapshot), `diskstate` (disk index), `cas` refs/blobs, `fomodchoices`
  (FOMOD presets).

## SQLite

- Pure Go (`modernc.org/sqlite`) — `CGO_ENABLED=0` is a project invariant, so no cgo
  drivers or `golang-migrate`.
- WAL with a single writer: keep write transactions short and never hold one across
  network or filesystem work (downloads, extraction, CAS writes, game-dir sync).
- `errcheck` is on (`.golangci.yml`): write-path `Close` errors must be checked.
