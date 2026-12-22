---
title: Files and folders
topics: gtf-files, folders, file-locations, wpmu-files
section: Reference
order: 20
only: tui
---
# Files and folders

Where wpmu reads and writes things. `~` is your home folder. On Windows the data folder `~/.wpmu` is `%APPDATA%\WaypointMU` instead, and TinyFugue's `.tfrc` is in `%USERPROFILE%` (see the end of this page). The environment variable `WPMU_HOME` names another data folder on any system.

## Files you write

| file | purpose |
|---|---|
| `~/.tfrc` | TinyFugue's startup file; also looked for as `~/tfrc`, `./.tfrc` and `./tfrc`, in that order, and the first one found is loaded — [[Configuration and startup files]] |
| `~/.wpmurc` | the startup file wpmu and the WaypointMU Client share, loaded after `~/.tfrc`; created the first time as a commented starter |
| `~/.wpmu/worlds.tf` | the world list, shared with the WaypointMU Client: written by `/saveworld`, loaded at start; its name comes from the macro `WORLDFILE` (a `~/tiny.world` from before stays in use while there is no `worlds.tf`) — [[Worlds]] |
| any `.tf` file | your scripts, run with `/load` |
| any `.layout` file | layouts; searched in the current folder, `~/.wpmu/layouts` and wpmu's own — [[Panels and layouts]] |
| log files | wherever you point `/log` — [[Logging]] |

## Files wpmu keeps in ~/.wpmu

| path | contents |
|---|---|
| `config.json` | update settings: `update_check`, `update_channel` — [[Updating wpmu]] |
| `worlds.tf` | the world list (above) |
| `worldsets.tf` | per-world settings written by `/worldset` |
| `libs/`, `libs.lock` | libraries downloaded by the first-run prompt or `wpmu --fetch-libs` (`wpmu --libs` lists which copy is used) |
| `cache/` | downloads and compiled scripts kept between runs |
| `lua/`, `js/` | where `/loadlua` and `/loadjs` look for a relative name |
| `logs/` | `wpmu --headless` logs |
| `state.json` | decisions both clients remember: what you answered about each library, update settings, and when wpmu last looked for a new version ([[How the clients start]]). Written by the clients under a lock; `/wpstate` reads and changes it |
| `update-state.json` | from earlier versions: when wpmu last looked for an update; read once, then `state.json` takes over |
| `layouts/` | layouts saved with `/layout save` |
| `diagnostics/` | the diagnostics log, one file per day and client — [[/diaglog]] |
| `mudlet/<world>/` | the home folder of a Mudlet-mode world (its `/profile`), with its packages — [[Mudlet compatibility]] |
| `packages/<world>/` | WaypointMU packages installed in a world — [[Packages]] |
| `db/<world>/` | the SQLite databases a world's Lua scripts keep with `wpmu.db` — [[Lua API: more calls]] |
| `js-storage/<world>/` | what JavaScript scripts keep with `wpmu.store` and `wpmu.fs` — [[Storing data]] |
| `tls-pins.json` | the TLS certificates you pinned for worlds (`/worldset world tls=pin`; shared with the WaypointMU Client) |
| `squatter/` | the squatter's certificate, paired devices and pairing codes (`squatter_dir`; see [[Squatter security]]) |
| `restart-<pid>.state` | exists only for a moment during `/restart`, readable by you alone |

A few of these hold secrets: the squatter folder, the world file and a restart state file. wpmu writes them readable by you alone.

## The program and its library

| | user install | global install |
|---|---|---|
| program | `~/bin/wpmu` | `/usr/local/bin/wpmu` (a package: `/usr/bin/wpmu`) |
| library | `~/lib/wpmu` | `/usr/local/lib/wpmu` (a package: `/usr/lib/wpmu`) |

The library folder has `tf/` (TinyFugue's standard library files and its manual, unmodified), `wpmu/` (wpmu's own scripts: `layout.tf`, `identity.tf`, the demos in `examples/` and the layouts in `layouts/`), `docs/` and `install.json`, which records who installed it. See [[Installing wpmu]].

Libraries are not compiled into the program. When wpmu finds no installed TinyFugue library (`tf-lib`), it offers on first start to download it: it lists the version, size, licence and source and asks first, then installs it under `~/.wpmu/libs/` (recorded in `~/.wpmu/libs.lock` and checked at every start). `wpmu --fetch-libs` does the same from the command line (`--yes` skips the question, for scripts and `--headless`). `-L<dir>` or `$TFLIBDIR` points at another copy. Without it, wpmu still runs but TF compatibility is limited, and it says so.

Inside wpmu the variables `TFLIBDIR` (the TinyFugue library, `tf/`), `GTFLIBDIR` (wpmu's own scripts) and `TFHELP` (the bundled manual) tell you which copy is in use; `/echo %TFLIBDIR` prints one.

## Licenses and notices

The text of the GNU General Public License is `LICENSE` in the source tree and in release files, and `/help copyright` shows the notice of the TinyFugue library. See [[License and credits]].

## Windows

| | Windows |
|---|---|
| program | wherever you unpacked the zip: `bin\wpmu.exe` |
| library | `lib\wpmu` next to `bin` in the same folder (the zip bundles it) |
| data folder | `%APPDATA%\WaypointMU` (for example `C:\Users\you\AppData\Roaming\WaypointMU`), with the same contents as `~/.wpmu` |
| TinyFugue's startup file | `%USERPROFILE%\.tfrc` or `%USERPROFILE%\tfrc` |
| shared startup file | `%APPDATA%\WaypointMU\wpmurc.tf` |

`/sh` and `/quote !` run commands with the Windows command interpreter (`%COMSPEC%`, normally `cmd.exe`).
