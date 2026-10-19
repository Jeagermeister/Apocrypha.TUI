# P1-5 live verification — Proton exe-in-use guard (2026-10-19)

**Status:** PASS — the running Proton game is detected by the /proc maps
probe, and the sync guard refuses with the typed error.

## Why this was open

The original Linux guard probed the main executable with `O_WRONLY` and
treated `ETXTBSY` as "in use". Wine/Proton loads a Windows PE with
`open + mmap(PROT_EXEC)`, which does **not** set the inode's deny-write flag,
so the old probe reported "not in use" for exactly the games the beta targets
(P1-5). The fix scans `/proc/<pid>/maps` for the executable path in addition to
the kernel write-deny.

## Environment

- Game: **Subnautica** (Steam 264710), Proton
  `cachyos-11.0-20261014-slr-x86_64_v3`
- Installation 2, loadout 2 (`Loadout A`)
- Apocrypha worktree build (`diagnostics` verb added 2026-10-19)

## Procedure

1. Start the game through Steam (Proton):

   ```sh
   steam -applaunch 264710
   ```

2. Wait for the Proton process tree (`Subnautica.exe` under `proton
   waitforexitandrun`).
3. Run the health check:

   ```sh
   apocrypha diagnostics --game 264710 --loadout 2
   ```

4. Attempt an apply — the guard must refuse before any sync work:

   ```sh
   apocrypha loadout sync 2 --game 264710
   ```

## Observed

Health report (excerpt):

```text
0 error · 2 warn · 12 info · 121ms

! warn   Game is running — apply is blocked  [Subnautica]
! warn   Nexus session expired  [nexus]
· info   Applied at r35  [Loadout A]
· info   In sync — 4 group(s), 3 item(s)  [Loadout A]
· info   BepInEx loader present — 19 plugin file(s)  [Subnautica]
```

Apply refusal:

```text
error: executor: game's main executable is in use — unable to perform a Synchronize (Apply) operation: Subnautica.exe
```

## Conclusion

The Proton-specific in-use lane is now live-verified, not just unit-tested:
- `executor.ProbeExecutableInUse` sees the mapped PE under Wine/Proton
- `Services.Diagnose` surfaces it as a health-check warning
- `loadout sync` still fails fast with `ErrExecutableInUse` before touching disk

The F5 Diagnostics screen exposes the same check in the TUI.
