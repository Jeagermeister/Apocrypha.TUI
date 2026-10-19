# Development workflow

How a change moves from idea to merged. Project layout, commands and the traps
that matter are in `docs/ENGINEERING-NOTES.md`.

## Before you code

1. **Backlog item** — find it in `Work/02-Plan/05-Backlog.md` (phase sections) and read its
   acceptance notes and what is already DONE.
2. **Wireframe** — for anything visible, the matching file in `Work/03-Design/wireframes/`.
3. **Decisions** — search `Work/02-Plan/01-Strategy-and-Decisions.md` for an existing D-record
   before deciding anything structural. A new design decision gets the next D-number in the
   same shape (Decision / Why / Doc effects).
4. **Branch** — `git switch -c <type>/<short-name>` from an up-to-date `main`
   (`feat/`, `fix/`, `chore/`, `docs/`).
5. **Test surface** — decide which tests prove the change and which goldens or scenario
   suites it should (and should not) move.

## While you code

- Screens render from the Snapshot and emit intent messages; mutations live in the TUI
  root and `internal/app` services.
- A schema change is a new numbered migration plus the fingerprint golden, committed together.
- Golden diffs are reviewed, never regenerated just to get green.

## Before you push

```sh
make ci          # build, vet, gofmt, tests + ran-count floor, race, pinned golangci-lint
make install     # if the change is user-visible, so the installed binary matches
```

If `make ci` fails on something the change did not touch, raise it rather than working
around it — and never weaken a gate to get green.

## Commits and PRs

- One logical change per commit, conventional prefix (`feat(fomod): …`, `fix(sync): …`,
  `chore: …`); the body explains *why*. Cite backlog ids (`4.3`, `P1-5`) and D-numbers.
- PRs target `main` on the Gitea forge and are merged by the owner.

```sh
git push -u origin <branch>
tea pulls create --login gitea-opi6 --repo Jeagermeister/Apocrypha.TUI \
  --head <branch> --base main --title "<type(scope)>: <summary>" \
  --description-file <file.md>
```

## CI

`.gitea/workflows/ci.yaml` runs on the self-hosted ARM64 act_runner (label `ubuntu-latest`)
for pushes and PRs to `main`, plus `workflow_dispatch`. One job, `Build and Test`, 30-minute
timeout, in this order:

1. `CGO_ENABLED=0 go build -trimpath ./...`
2. `go vet ./...`
3. `gofmt -l .` must be empty
4. `go test -count=1 -json ./...`
5. Ran-count guard: individual passing tests must reach the workflow's floor
6. `go test -count=1 -race ./...`
7. `golangci-lint run --timeout 5m ./...` at the pinned `GOLANGCI_LINT_VERSION`

`make ci` (`scripts/ci.sh`) runs the same steps in the same order and reads the floor and
linter pin from the workflow file, so the two cannot drift.

### Reading CI results

`tea` carries the forge credentials; never copy its token into scripts or files. PR runs
list with an empty branch column, so match on the head commit:

```sh
R=Jeagermeister/Apocrypha.TUI
sha=$(git rev-parse HEAD)
tea api --login gitea-opi6 "repos/$R/actions/runs?limit=10" \
  | jq -r --arg s "$sha" '.workflow_runs[] | select(.head_sha==$s) | "\(.id) \(.event) \(.status) \(.conclusion)"'
tea actions runs view --login gitea-opi6 --repo $R <run-id>      # summary + jobs
```

A run takes a couple of minutes. When one fails, find the failing step, then read only that
job's log:

```sh
tea api --login gitea-opi6 "repos/$R/actions/runs/<run-id>/jobs" \
  | jq -r '.jobs[] | .id as $j | .steps[] | select(.conclusion!="success" and .conclusion!="skipped") | "\($j) \(.name) \(.conclusion)"'
tea actions runs logs --login gitea-opi6 --repo $R <run-id> --job <job-id> | tail -80
```

## After merge

```sh
git switch main && git pull --ff-only
git branch -d <branch> && git push origin --delete <branch>
```
