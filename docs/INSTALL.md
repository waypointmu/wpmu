# Installing and updating wpmu

## The installer (WayPointMU-Setup)

`WayPointMU-Setup` is one file that installs wpmu, the desktop client and the signed libraries, with a graphical wizard
(double-click it), a full-screen text wizard (run it in a terminal), or no questions (`--yes`). It is built from the
releases of this repository and of the client by [waypointmu-installer](https://github.com/waypointmu/waypointmu-installer).

| | for you (default) | for everyone (`sudo`, `--scope global`) |
|---|---|---|
| programs | `~/.local/bin` (you may choose another folder) | `/usr/local/bin` |
| wpmu's own scripts | `~/.local/lib/wpmu` | `/usr/local/lib/wpmu` |
| signed packages | `~/.wpmu/pkgs/<name>/<version>/`, with `~/.wpmu/packages.json` beside `pkgs/` | `/usr/local/share/waypointmu/pkgs/<name>/<version>/`, with `/usr/local/share/waypointmu/packages.json`, read in place by every account |
| settings for everyone | | `/etc/wpmu/common.rc` (a file you may edit; it is kept when you uninstall) |
| your files | `~/.wpmu` (also where the wizard installs by default) | `~/.wpmu` per user |

`wpmu --paths` lists every place wpmu looks, which one it uses, and why it skips the others; `wpmu --libs` says where
each library it needs is found.

## Install with the shell script

```
curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh              # just you
curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh -s -- --global   # everyone on the machine
```

| | user (default) | `--global` |
|---|---|---|
| program | `~/bin/wpmu` (and `~/bin/gtf`, a symlink to it) | `/usr/local/bin/wpmu` (and `/usr/local/bin/gtf`) |
| library | `~/lib/wpmu` (`tf/`, `wpmu/` (and a `gtf/` copy for old scripts) with the demos in `wpmu/examples/`, `docs/`) | `/usr/local/lib/wpmu` |
| privileges | none | uses `sudo` when needed |
| your files | `~/.wpmu` (settings, update state, layouts) | `~/.wpmu` per user |

The installer asks which folders to use and whether to check for updates daily (answers come from your terminal
even when piped from curl). Every question has a switch, so it also runs unattended:
`--user|--global`, `--prefix DIR`, `--bindir DIR`, `--libdir DIR`, `--update-check|--no-update-check`,
`--channel stable|prerelease`, `--version 0.0.2`, `--yes`, `--uninstall`.

It downloads the release tarball for your OS and CPU (Linux, FreeBSD, macOS; amd64 or arm64; there are no 32-bit builds), verifies
its SHA-256 against the release's `SHA256SUMS` (it refuses to install anything it cannot verify), and replaces the
program atomically, so it is safe to run while an old wpmu is running. Re-running it upgrades; an up-to-date
install is left alone. `--uninstall` removes the program and library (never `~/.wpmu`).

A release tarball unpacks to `wpmu-VERSION-os-arch/` with `bin/wpmu`, `bin/gtf` (a symlink to `wpmu`, the
program's name from before the rename), `lib/wpmu/`, `install.sh`, `README.md`, `LICENSE`.
The standard library is the `cairn-gtf` package, and wpmu needs it to have its commands; TinyFugue's library is not
used. A release archive ships it beside the program; without it (a build from source) run `wpmu --fetch-libs`. All
libraries (`cairn-gtf`, the help, optional script libraries) are never compiled into the binary (waypointmu ruling R6): they come from the signed WaypointMU package
repository ([waypointmu-packages](https://github.com/waypointmu/waypointmu-packages)) into `~/.wpmu/pkgs`. The
installer offers to download them (`--no-fetch-libs` skips that); otherwise wpmu offers at its first start, and
`wpmu --fetch-libs [--yes]` does the same from the command line. Without them wpmu still starts, `--headless`
included, with no help pages and without WaypointMU's additions.

### Upgrading from wpmu 0.4

A running 0.4 session does not need to quit: after installing, type `/restart` in it. Connections stay open; see
[RESTART.md](RESTART.md#coming-from-wpmu-04) for what is carried.

### Upgrading from gtf

gtf was wpmu's name before. Run the installer: once wpmu is in place it removes the old `gtf` program and
`PREFIX/lib/gtf` (carrying your `local.tf` over), and `gtf` stays as a name for wpmu. It never touches your own files:
`~/.gtfrc` is still read, `~/.gtf` is moved or copied to `~/.wpmu` when wpmu first runs and is left for you to delete,
and TinyFugue's files (`~/.tfrc`, `~/tiny.world`) are as they were.

### Where wpmu finds its scripts and libraries

`wpmu --paths` prints all of this for your machine. In short:

- **wpmu's own scripts** are one copy that matches the program's version: `$WPMU_LIBDIR`, or the folder beside the
  program (`../lib/wpmu`, marked by its `VERSION` or `install.json` file), then `~/.wpmu/lib/wpmu`, `~/lib/wpmu`,
  `/usr/local/lib/wpmu`, `/usr/lib/wpmu`. A folder that says it is another version is skipped.
- **Signed packages** (`cairn-gtf`, `help`, the desktop client's object editor, and others) are in
  `<folder>/pkgs/<name>/<version>/`, with `<folder>/packages.json` beside `pkgs/`: the index of what is installed there and
  what each package is for (its signed manifest, its platforms, who signed it). The folders are `~/.wpmu`,
  `/usr/local/share/waypointmu` and `/usr/share/waypointmu`. Each program uses only the packages that name it: wpmu the
  libraries, the desktop client those and its own packages. The newest version that fits wins; on a tie yours wins.
  Global ones are read where they are, never copied into your home. What is switched on, the permissions granted and the
  settings are your own, kept in `~/.wpmu/gmcpkg`; a package can be on in the desktop client and off in wpmu.
- **Your own copies**: a file in `~/.wpmu/lib/<id>/` replaces the same file of the package, file by file.
- **Startup files** run in this order, later ones changing what earlier ones set: `/etc/wpmu/common.rc` (and `/etc/wpmurc`),
  `/etc/wpmu/tui.rc`, then yours (`~/.tfrc`, `~/.wpmurc` or `~/.wpmu/common.rc`, `~/.wpmu/tui.rc`) and `./.tfrc`. The
  system files are ignored unless root owns them and nobody else can write them; `--no-system-rc` skips them (for root, or
  while developing). A site that must keep a setting fixed uses `/restrict`, which can only be made stricter.
- **Library download**: `wpmu --fetch-libs` puts libraries in `~/.wpmu/pkgs`; `wpmu --install-libs [--system] [folder|file.mudcpk...]`
  installs signed package files you already have, whatever program each is for (what the installer does).
- **Update** of a root-owned wpmu asks before it elevates (pkexec on a desktop, sudo in a terminal) and only then.

Put your own startup commands in `~/.tfrc` (wpmu also reads `~/tfrc`, `./.tfrc` and `./tfrc`; the file name is TinyFugue's), and
anything meant for every user of a machine in `/etc/wpmu/common.rc` or `/etc/wpmu/tui.rc`. The standard library also
loads a `local.tf` of your own from `~/.wpmu/lib/gtflib/` (files there are used in place of the packaged ones of the
same name).

### Debian/Ubuntu and RedHat/Fedora packages

Each release also publishes `wpmu_VERSION_ARCH.deb` and `wpmu-VERSION-1.ARCH.rpm` (amd64, arm64; a pre-release such as `0.0.2-alpha1` is packaged as `0.0.2~alpha1`, which sorts before `0.0.2`):

```
sudo apt install ./wpmu_0.0.2_amd64.deb          # or: sudo dpkg -i ...
sudo dnf install ./wpmu-0.0.2-1.x86_64.rpm        # or: sudo rpm -i ...
```

They install `/usr/bin/wpmu` (and `/usr/bin/gtf`, a symlink to it) and `/usr/lib/wpmu`, and `lib/wpmu/install.json` marks them as owned by the package
manager. The package build is compiled with `-tags pkgbuild`: it contains **no code to fetch or install anything
from GitHub** (the binary is about 1.6 MB smaller). `/update` there only compares the running wpmu with the one the
package manager has installed on disk:

- same version: "this is the newest wpmu installed on this system", and that newer releases are for your system
  administrator to install (`sudo apt install --only-upgrade wpmu`, `sudo dnf upgrade wpmu`);
- a newer one is installed (the administrator upgraded the package while your wpmu was running): it says so, and
  `/update -r` restarts into it without dropping your connections.

`/update -y` explains that it cannot install. The same message appears once at startup when a newer installed
version is waiting. A normal-build wpmu that happens to live in `/usr/bin` or has a package record is treated the
same way and never overwrites those files. The shell installer above stays the way to install without a package
manager (and without root).

### macOS and Linux: Homebrew

```
brew install itsnotyoutoday/tap/wpmu          # the tap is github.com/itsnotyoutoday/homebrew-tap
brew upgrade wpmu
```

Brew installs the release binary and library under its Cellar (with `gtf` a symlink to `wpmu`) and records `managed_by: brew` in `lib/wpmu/install.json`.
Like the deb/rpm packages, brew owns those files: `/update` only reports a newer version and says `brew upgrade wpmu`.
Each release publishes the formula as `wpmu.rb` (rendered by `scripts/homebrew_formula.sh`); copying it to the tap's
`Formula/wpmu.rb` is the one manual step of a release (it can be automated with a token for the tap repository).

## Update

| | |
|---|---|
| `/update` | look on GitHub and say whether a newer version exists |
| `/update -y` | install it: the program and the library directory are replaced together; the old ones are kept as `wpmu.old` and `lib/wpmu.old`; your `local.tf` is carried over. The running wpmu keeps going |
| `/update -y -r` | install and restart into the new version without dropping connections (see RESTART.md; where in-place restart is not available it tells you to restart by hand) |
| `/update -channel=stable` | follow only final releases (`prerelease`, the default, also takes alpha/beta) |
| `/update -check=off` | stop the once-a-day check at startup |
| `wpmu --update [-y]` | the same from a shell, without starting the client; use `sudo wpmu --update -y` for a global install |

Updating needs permission to write where wpmu is installed. If you do not have it, wpmu says so and shows the
`sudo wpmu --update -y` command. Nothing is touched before the download has been verified. A development build
(no release version) never updates itself.

At startup wpmu tells you in one line when a newer version is known (it asks GitHub at most once a day, never
blocks, and stays silent when offline). Set `WPMU_NO_UPDATE_CHECK=1` to switch that off for a session.

Settings live in `~/.wpmu/config.json` (`update_check`, `update_channel`); the last check in `~/.wpmu/state.json` (`tui.update`; earlier versions kept it in `update-state.json`, which is still read until the first check writes the new place).

## Releasing (maintainers)

Tags: `v0.0.2-rel` is a final release (files and version `0.0.2`),
`v0.0.2-alpha1` / `-beta1` are pre-releases. Pushing such a tag runs `.github/workflows/release.yml`, which tests,
builds every platform with `scripts/dist.sh` and publishes the tarballs plus `SHA256SUMS`.

`make dist` builds the tarball for this machine; `make dist-all` every platform; `make packages` the .deb and .rpm
(needs `nfpm`, or network access for `go run`; the packaging in `packaging/nfpm.yaml` is built by CI on release). `scripts/test_install.sh` tests
the installer and the updater end to end against a local fake of GitHub.

The `.deb`, `.rpm` and Homebrew steps of the release workflow only run when the repository variable
`PUBLISH_PACKAGES` is `true` (Settings > Secrets and variables > Actions > Variables); until then a release publishes just
the tarballs and the checksums that the installer and `/update` use.
