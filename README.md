# Apocrypha.TUI

Apocrypha.TUI is a mod manager for PC games on Linux. It runs in a terminal and ships as one static binary. Each set of mods is a loadout with a full revision history, much like a git branch. The tool changes the game directory only through a 3-way merge, so it keeps the files that the game or the user changed. It is a spec-driven Go port of the C# [Apocrypha](https://github.com/Jeagermeister/Apocrypha) mod manager.

## What it does

- **Loadouts with history.** Each change to a loadout is a revision in a journal. You can list, diff and revert revisions. A revert adds a new revision, so the history stays linear.
- **Safe sync to the game directory.** A 3-way merge compares the loadout, the last applied state and the disk. It does not overwrite a file blindly. It refuses to change files while the game runs, also under Proton.
- **Content-addressed store.** Each mod file is stored one time under its sha256 hash and compressed with zstd. Reference counts control the garbage collection.
- **Mod sources.** Nexus Mods: OAuth or API key login, `nxm://` browser links, resumable downloads and mod updates. Local archives: zip, 7z, rar and tar.
- **Installers.** A FOMOD wizard remembers your choices. BepInEx rules cover 210 games. Bethesda plugin load order and a generic installer are also included.
- **Steam and Proton.** It finds Steam games and their Proton prefixes. It starts a game through Steam, waits for the game to exit, then records the files that the game changed.
- **One static binary.** Pure Go with `CGO_ENABLED=0`, SQLite in WAL mode, a Bubble Tea v2 TUI and a CLI. The global `--json` flag gives JSON output for scripts.

## Status

Apocrypha.TUI is in development and is not at v1.0. The core works, and live tests on real Steam games under Proton passed. [`docs/STATUS.md`](docs/STATUS.md) has the details and the evidence.

- **Works today:** Steam detection, loadouts, revisions, sync and game start. Also the local library, FOMOD, BepInEx, Nexus login, downloads, mod updates, the TUI screens and release packages.
- **Not done:** plugin sort order and conflicts, Nexus collections and the Steam depot-cache check. Also an AppImage, in-place self-update and the v1.0 performance and robustness work. The Nexus free-account download path has no live test yet. Mod updates for free accounts are not connected yet.
- **Deferred:** Thunderstore and mod.io sources (decision D41), and SKSE/F4SE script-extender start (decision D48).
- **Data:** it does not read the datastore of the C# Apocrypha. Add each game again.

## Install a release build

Release builds are on the [GitHub releases page](https://github.com/Jeagermeister/Apocrypha.TUI/releases). Each release has archives for `linux/amd64` and `linux/arm64`, a `checksums.txt` file with sha256 sums, and `.deb`, `.rpm` and Arch packages.

To install an archive for your user only, with no root access:

1. Download `apocrypha_<version>_linux_<arch>.tar.gz` and `checksums.txt`.
2. Run `sha256sum --ignore-missing -c checksums.txt`.
3. Run `tar -xzf apocrypha_<version>_linux_<arch>.tar.gz`.
4. Run `./install.sh` from the directory with the extracted files.
   The script installs to `~/.local`. For a system-wide install, run `PREFIX=/usr sudo -E ./install.sh`.

To install a package, use your package manager:

```sh
sudo apt install ./apocrypha*.deb
sudo dnf install ./apocrypha*.rpm
sudo pacman -U ./apocrypha*.pkg.tar.zst
```

The install does not change your default URL handlers. To open Nexus "Mod Manager Download" links in Apocrypha, run `apocrypha associate-nxm`.

### Firefox and nxm:// links

Chrome and Chromium send `nxm://` links to `xdg-open`. Firefox uses its own `network.protocol-handler.*` preferences and can ask you on first use. After `apocrypha associate-nxm`, run `setup-firefox-nxm.sh` one time and restart Firefox. The script is in the release archive and in `scripts/` in the repository. It adds three preferences to `user.js` in the default profile. Flatpak and Snap builds of Firefox can need the same preferences in their own profile.

## Build from source

You need Go 1.27.1 or later (see `go.mod`), `git` and `make`.

```sh
make build        # build bin/apocrypha; the version comes from git describe
make install      # install the binary, apocrypha-launch, desktop entry and icons to ~/.local
make uninstall    # remove the files that make install added
make test         # go test -count=1 ./...
make race         # the tests with the race detector
make lint         # golangci-lint (install v2.15.0 first)
make ci           # all CI checks in CI order: build, vet, gofmt, tests, race, lint
make hooks        # one time for each clone: link the git hooks from .githooks/
make snapshot     # GoReleaser snapshot build in dist/ (needs goreleaser v2.18.3)
```

To install to a different place, set `PREFIX`, for example `make install PREFIX=/opt/apocrypha`.

```sh
apocrypha                # open the TUI (needs a terminal)
apocrypha --help         # list the CLI commands
apocrypha status         # show the paths, the look, the datastore and the managed games
apocrypha diagnostics    # run the health checks
apocrypha version        # show the version, Go version, platform and source checkout
```

In the TUI, press F1 for help, ctrl+P for the command palette and q to quit. The desktop entry runs `apocrypha-launch`. This script opens a terminal with the window class `Apocrypha`, so GNOME, KDE and XFCE show the Apocrypha icon.

## Update and uninstall

`apocrypha update` works in two ways:

- **Build from a checkout.** `make` writes the checkout path into the binary. `apocrypha update` runs `git pull --ff-only` and `make install` in that checkout. With `--check`, it only shows how many commits the checkout is behind.
- **Release build.** `apocrypha update` reads the latest release from the public GitHub release feed. It shows the asset for your CPU and your install type: archive, `.deb`, `.rpm` or Arch. It does not install the asset yet (plan task 7.5).

```sh
apocrypha update --check          # check only
apocrypha update --skip v0.2.0    # stop the reminder for this release tag
apocrypha update --unskip         # start the reminders again
```

`APOCRYPHA_RELEASE_TOKEN` is optional. It raises the API rate limit and gives access to a private feed. For the feed of a fork, set `APOCRYPHA_RELEASE_API` to the API URL of that repository.

`make uninstall` removes the program files. `apocrypha uninstall --yes` removes the data directory (datastore, CAS blobs and archives), the configuration, the logs and the caches. With `--keep-config`, it removes only the data directory. It does not touch game directories. It refuses a data directory that has no Apocrypha datastore and no CAS store.

## Configuration

The look is set in `~/.config/apocrypha-tui/config.toml`, or in `$XDG_CONFIG_HOME/apocrypha-tui/` if that variable is set. The Settings screen in the TUI changes the same values and applies them at once. These values are the defaults:

```toml
palette = "mod console"   # dark | mod console | dracula | nord | tokyo night | monokai | light
density = "standard"      # compact | standard | heavy
border_style = "heavy"    # rounded | heavy | ascii | none
layout_shape = "B"        # A | B | C (A and C add a sidebar at 110 columns or more)
```

The color depth comes from `COLORTERM` and `TERM`. If your terminal reports the wrong depth, set `APOCRYPHA_COLOR` to `truecolor`, `ansi256`, `ansi16` or `none`. `NO_COLOR=1` turns off all color. `apocrypha status` shows the active look and color profile.

## Documentation

| Document | Contents |
|---|---|
| [`docs/STATUS.md`](docs/STATUS.md) | Status by phase, live test evidence, open and deferred work, plan documents |
| [`docs/ENGINEERING-NOTES.md`](docs/ENGINEERING-NOTES.md) | Code map, commands, rules and traps that affect many parts |
| [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) | How a change moves from idea to merge: branch, checks, pull request, CI |
| [`internal/sync/README.md`](internal/sync/README.md) | Synchronizer pipeline, scenario suite and the exe-in-use guard |
| [`internal/store/README.md`](internal/store/README.md) | Migrations, journal and CAS |
| [`internal/installer/README.md`](internal/installer/README.md) | Installer chain, FOMOD and the BepInEx rules |
| [`internal/ui/README.md`](internal/ui/README.md) | TUI structure and design system |
| [`Work/00-Executive-Summary.md`](Work/00-Executive-Summary.md) | The plan in one page |
| [`Work/02-Plan/01-Strategy-and-Decisions.md`](Work/02-Plan/01-Strategy-and-Decisions.md) | Decision records D1 to D49 |
| [`Work/02-Plan/05-Backlog.md`](Work/02-Plan/05-Backlog.md) | Task backlog; the phase sections are the source of truth for progress |
| [`Work/03-Design/wireframes/`](Work/03-Design/wireframes/) | Screen specifications |

## Lineage and license

GPL-3.0-only. Apocrypha.TUI is a spec-driven port of [Apocrypha](https://github.com/Jeagermeister/Apocrypha), a hard fork of the archived [Nexus Mods App](https://github.com/Nexus-Mods/NexusMods.App). The repository has no C# source code. [`NOTICE.md`](NOTICE.md) and [`LICENSES/HARVESTED.md`](LICENSES/HARVESTED.md) list the provenance of the harvested test data and assets. This project is not affiliated with or endorsed by Nexus Mods or Black Tree Gaming Ltd.
