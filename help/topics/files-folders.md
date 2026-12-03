---
title: Files and folders
topics: gtf-files, folders, file-locations, wpmu-files
section: Reference
order: 20
---
# Files and folders

Where wpmu reads and writes things. `~` is your home folder.

## Files you write

| file | purpose |
|---|---|
| `~/.tfrc` | your startup file; also looked for as `~/tfrc`, `./.tfrc` and `./tfrc`, in that order, and the first one found is loaded — [[Configuration and startup files]] |
| `~/tiny.world` | the world file written by `/saveworld` and read by `/loadworld`; its name comes from the macro `WORLDFILE` — [[Worlds and world files]] |
| any `.tf` file | your scripts, run with `/load` |
| any `.layout` file | layouts; searched in the current folder, `~/.wpmu/layouts` and wpmu's own — [[Panels and layouts]] |
| log files | wherever you point `/log` — [[Logging]] |

## Files wpmu keeps in ~/.wpmu

| path | contents |
|---|---|
| `config.json` | update settings: `update_check`, `update_channel` — [[Updating wpmu]] |
| `update-state.json` | when wpmu last looked for an update, and what it found |
| `layouts/` | layouts saved with `/layout save` |
| `cmcp/packs/` | layout and theme packs fetched from games, filed by host and checksum |
| `cmcp/consent.json` | your answers to pack questions and the pack signing keys you have trusted |
| `cmcp/prefs.json` | the saved width of the game output on console screens |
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
