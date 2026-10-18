# G1 live re-run — operator runbook (P1-6 / P1-5)

> **Executed 2026-10-17 — no need to repeat P1-6.** No Man's Sky, artifact
> `docs/g1-session-20261017-204150-275850.md`: **50/50 assertions, 13 steps,
> 166 s, 152 s tracked launch**, clean provenance, no residue. The remaining
> live item is **P1-5** (the Proton exe-in-use check below), which was not
> recorded during that run.

The committed G1 sessions' launch steps were 30.6 s / 19.1 s / ~5 s, back to
back within three minutes — they cannot be three real play sessions. The sync
half of G1 is proven; the **launch half** is not. This runbook produces the
honest artifact and simultaneously checks the Proton executable-in-use guard
(the review's test gap #8).

## Preconditions

1. **Steam is running** and the target game is installed.
2. **Tracked tree clean:** `git status --porcelain --untracked-files=no` must
   print nothing. The gate refuses tracked dirt; untracked files are recorded
   but do not block. (`G1_ALLOW_DIRTY=1` overrides only for debugging — never
   for the keystone artifact.)
3. The gate **always rebuilds** unless `APOCRYPHA_BIN` is set; do not point it
   at a stale binary.
4. Pick the target: Subnautica (264710, default), NMS (275850), Bannerlord
   (261550).

## Live run

```sh
make g1
# or: G1_APPID=275850 ./scripts/g1-walkthrough.sh
```

While the gate is blocked in the launch step, the game is running. **Leave it
open for at least 60 seconds** (the gate requires `launch_wait_ms >= 60000`),
then close it so the reaper wait returns and the post-run sync runs.

The gate writes `docs/g1-session-<ts>-<appid>.md` with the binary sha256, full
commit, provenance, the launch wait, and the sha256+mtime invariant. Commit
that file as the evidence.

If the run fails mid-way, the gate now resets/unmanages the test installation
and removes `G1Probe` automatically. Check that the game folder has no
`G1Probe/` residue before retrying.

## Proton exe-in-use check (while the game is still open)

The gate uses an isolated XDG root (`G1_DATA`, default `/tmp/apocrypha-g1`).
From a second terminal, point at the same root and try to apply while the game
is running:

```sh
export XDG_DATA_HOME=/tmp/apocrypha-g1/data
export XDG_CONFIG_HOME=/tmp/apocrypha-g1/config
export XDG_STATE_HOME=/tmp/apocrypha-g1/state
export XDG_CACHE_HOME=/tmp/apocrypha-g1/cache
apocrypha loadout list --json          # find the active loadout id
apocrypha loadout sync <id> --json     # MUST FAIL: executable is in use
```

Expected: a non-zero exit and `executor: game's main executable is in use …`.
If the sync **succeeds**, the `/proc/*/maps` probe is not detecting the
running Proton game — record that in the session/triage; it is a P1-5
regression.

## After the run

- Commit the session artifact.
- Update `Work/05-AI-Review-2026-10-17.md` / `Work/06-Review-Triage-2026-10-17.md`
  status for P1-5/P1-6.
- If the launch step passed, the 1.7 exit criterion and the keystone's launch
  half are finally verified in the record.
