---
title: How the clients start
topics: boot, boot order, boot sequence, start-up order, startup order, load order, cairn-tf, stdlib.wpmu.tf, stdlib.wpmu-tui.tf, stdlib.wpmu-gui.tf, safe mode, --safe, --no-stdlib, --no-rc, --no-ext, --stdlib, WPMU_BOOTMODE, WPMU_STDLIB, wpmu_bootmode, wpmu_stdlib, wpmu_cairn, state.json, ledger, wpstate, decisions, repair
section: Start here
order: 61
---
# How the clients start

Both clients start the same way, and the start is written in TF. The program only finds and loads one file: the entry point of
**cairn-tf**, WaypointMU's own TF library. That file checks the libraries, asks about missing ones, loads them, and then runs your
startup files. Because it is a library, a fix to the start-up comes as a library update, not a new release of the clients, and you can
read it: it is in the `cairn-tf` folder of your library folder (`/echo %wpmu_cairn`).

## The order

| step | what happens |
|---|---|
| 1 | the program reads the decisions file (`state.json`, below) into `wpstate_` variables, and sets `wpmu_front` |
| 2 | cairn-tf checks the libraries. If one is missing and you have not said no to it before, it asks once whether to download it; the start waits for your answer |
| 3 | TinyFugue's library (tf-lib) and its key bindings are loaded, then cairn-tf's `/lconnect` and `/rconnect` and its `/addworld` and `/listworlds` (which open the world windows when typed: [[/wpmu_dialog]]) |
| 4 | the parts for this client: in wpmu, the panel keys (`Ctrl-O` and the `Ctrl-X` family: [[Panel focus]]); the WaypointMU Client has its own menus and shortcuts and adds no keys |
| 5 | the saved worlds (`~/.wpmu/worlds.tf`) |
| 6 | your startup files ([[Startup files]]) |
| 7 | extensions start, then the worlds that connect at start (wpmu: the `-c` commands and the world named on the command line). Then the hook `WPMU_BOOT_DONE` runs |
| after | once a day, in the background, a check for library updates |

Your startup files come after cairn-tf and tf-lib, so anything they set up you can change: rebind a key, `/undef` a macro. They also
come before extensions start and worlds connect, so a `/set` there is in place when that happens.

Scripts in Lua and JavaScript start per world, when the world connects (or when a startup file runs `/loadlua`, `/loadjs` or
`/connect`), never before step 6. When a world has connected and its scripts are ready, the hook `WORLD_READY` runs with the world's
name.

```
/def -hWPMU_BOOT_DONE hello = /echo Everything is loaded.
/def -hWORLD_READY ready = /echo %1 is ready.
```

The files: `stdlib.wpmu-tui.tf` is wpmu's entry point and `stdlib.wpmu-gui.tf` the WaypointMU Client's; both load
`stdlib.wpmu.tf`, which holds the steps above as ordinary macros.

## Questions at the start

When a library is missing, the question lists each one with its version, size, licence and the address it comes from:

* wpmu prints the question in the output and takes the answer from the next key you press: `y`, `n`, or Enter for the answer in
  capitals. Other keys go to the input line as usual.
* The WaypointMU Client shows a dialog with **Yes** and **No**. Closing it means no.

A no is remembered, and you are not asked again at every start. [[/lib]] installs a library later, and `/lib decide <id> ask` lets
the start ask again. Update questions work the same way: a no skips that version until a newer one comes out.

Before cairn-tf itself is installed, the program offers it: wpmu in the terminal before its screen opens, the WaypointMU Client in its
**Libraries** dialog. Without cairn-tf the clients start the way they always did: tf-lib, the saved worlds and your startup files.

## Decisions are kept in state.json

Your answers are kept in `state.json` in the data folder (`~/.wpmu/state.json`; on Windows `%APPDATA%\WaypointMU\state.json`). Both
clients share it, because a library is shared too: say no in one and the other does not ask either. Both may run at once: every change
is written under a lock and only changes its own entry.

At the start each client reads the file into variables whose names start with `wpstate_`. The name is the path in the file with
every part in lower case and other characters turned into `_`:

| variable | holds |
|---|---|
| `wpstate_lib_tf_lib_decision` | `installed`, `declined` or empty (ask) |
| `wpstate_lib_tf_lib_autoupdate` | `ask`, `on` or `off` |
| `wpstate_lib_tf_lib_lastcheck` | when updates were last looked for (seconds since 1970) |
| `wpstate_libdefaults_autoupdate` | the update setting for libraries that have none of their own |

The file has a part both clients share and a part for each client; when a shared name and a client's own name come out the same,
the client's own wins. `/wpstate list` shows each variable and where it came from ([[/wpstate]]).

A `/set` of a `wpstate_` variable is **not** saved: it holds for that session. So a line in your startup file overrides a recorded
choice every time without changing the file, for example `/set wpstate_libdefaults_autoupdate=off`. To change what is recorded, use
[[/lib]] (`/lib decide`, `/lib autoupdate`), [[/wpstate]], or in the WaypointMU Client Preferences > Scripting > Built-in libraries.

A missing or damaged `state.json` means "ask" for everything; a damaged one is kept as `state.json.bad` when the next answer is
written. It never stops a client from starting.

## Start options

| option | starts |
|---|---|
| `--safe` | with no libraries (not even tf-lib), no startup files, no extensions and no automatic connections: only the saved worlds are loaded. For repairs |
| `--no-stdlib` | without cairn-tf and its library checks; tf-lib, the saved worlds and your startup files still load |
| `--no-rc` | without your startup files (wpmu's `-f` does the same) |
| `--no-ext` | without extensions, enabled modules and automatic connections |
| `--stdlib=<path>` | from another standard library: a file used as the entry point, or a folder holding `stdlib.wpmu.tf` and `stdlib.wpmu-tui.tf` or `stdlib.wpmu-gui.tf`. For developing the library, your own distribution, or debugging |

They work for both programs: `wpmu --safe`, and the same options given to the WaypointMU Client program. The WaypointMU Client also
has **Help > Restart in Safe Mode**. The environment variable `WPMU_BOOTMODE` (for example `WPMU_BOOTMODE=safe`, or
`no-rc,no-ext`) and `WPMU_STDLIB` do the same; an option on the command line wins. The options combine: `--stdlib` works with
`--no-rc` and `--no-ext`.

In every mode the client opens, says which mode it started in, and lists the repair commands. The read-only variable `wpmu_bootmode`
is `normal`, or the modes in use separated by spaces (`safe`, `no-stdlib`, `no-rc`, `no-ext`). `wpmu_stdlib` is the `--stdlib` path,
empty otherwise.

A `--stdlib` path need not be signed, since you chose it yourself; the client says `Booting the standard library from <path>`. If the
path is missing or cannot be read, the client says so and starts in safe mode instead, so the mistake does not go unnoticed.

## When something goes wrong

A mistake in the start-up never keeps the client from opening. An error in cairn-tf is reported with its file and line, and your
startup files still run. To repair:

1. start in safe mode: `wpmu --safe`, or **Help > Restart in Safe Mode**;
2. `/lib status` shows each library, its version and what was decided about it;
3. `/lib install <id>` fetches a missing or damaged library, and `/lib decide <id> ask` takes back a no;
4. `/package disable <id>` switches off a package that breaks the start ([[Packages]]);
5. start normally again.

See also: [[Startup files]], [[Libraries]], [[/lib]], [[/wpask]], [[/wpstate]], [[Hooks]].
