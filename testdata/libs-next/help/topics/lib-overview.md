---
title: The TinyFugue library
topics: library, lib, stdlib, stdlib.tf, standard library, local.tf, library files
section: Library
order: 1
---
# The TinyFugue library

Many of the commands you use every day (`/trig`, `/hilite`, `/addtiny`, `/send`, the status line fields, the default key bindings) are
not built into WaypointMU. They come from **tf-lib**, TinyFugue's own standard library: a folder of script files written in the
TinyFugue language. WaypointMU runs these files unchanged, so the commands behave exactly as they do in TinyFugue.

tf-lib is TinyFugue's library, not WaypointMU's. It is distributed under TinyFugue's licence and carries TinyFugue's copyright notice;
see [[Copyright and licence]].

## Getting the library

tf-lib is not built into either client. The first time you start wpmu or the WaypointMU Client without it, the client offers to
download it (it shows the version, size, licence and source before asking). You can also fetch it later with `/fetch_libs`. See
[[Libraries]] for where it is stored, how it is checked, and how to point a client at a copy of your own.

Without tf-lib the clients still run, and the commands listed under "Built-in copies" below still work, but the rest of what this
section describes is missing, and the client tells you that TinyFugue compatibility is limited.

The variable `TFLIBDIR` holds the folder the library was loaded from:

```
/echo %TFLIBDIR
```

## What is loaded at startup

Both clients load the library the same way, before any of your own files:

1. `stdlib.tf`, the standard library. It defines the everyday commands and then loads a few more files from the same folder:
   `tfstatus.tf` (the status line fields), `kbbind.tf` (the default key bindings), `world-q.tf` (the queue of worlds with new
   text), `color.tf` (colour variables), `changes.tf` and `at.tf`.
2. `local.tf` from the library folder, which `stdlib.tf` loads last. It is meant for settings every user of a shared installation
   should get, and it is normally empty. When the library is downloaded into your WaypointMU folder, the client creates an empty
   `local.tf` if there is none, and an update keeps yours.
3. wpmu then loads its own additions; the WaypointMU Client sets up its own.
4. Your personal startup files: see [[Startup files]].

Each file loaded shows a line such as `% Loading commands from .../stdlib.tf.` Because your startup files come last, anything you put
in them can change a library setting or redefine a library command.

## Loading the optional files

The other files in the folder are loaded only when you ask. Use `/require`, which loads a library file once and does nothing if it
is already loaded:

```
/require lisp.tf
/require textutil.tf
```

`/load` would load the file again every time. Files that need other library files `/require` them themselves (`textutil.tf` pulls
in `lisp.tf`, for example). To have one at every start, put the `/require` line in your startup file. `/require -q` loads without
the "Loading commands" line.

| File | What it gives you | Page |
|---|---|---|
| `textutil.tf`, `grep.tf`, `tr.tf` | grep, head, word count and other text filters | [[Text utilities]] |
| `lisp.tf` | word-list helpers such as `/car` and `/reverse` | [[List utilities]] |
| `alias.tf` | `/alias`: commands you type without a slash | [[Aliases]] |
| `tick.tf` | a countdown for games with regular ticks | [[Tick timers]] |
| `at.tf` | run a command at a clock time (loaded at startup) | [[Running commands at a time]] |
| `quoter.tf`, `pcmd.tf` | send macros, files or command output to the game | [[Quoting helpers]] |
| `map.tf`, `spedwalk.tf` | record a path, walk it back, speedwalking | [[Mapping and speedwalking]] |
| `tintin.tf` | TinTin-style command names | [[TinTin-style commands]] |
| `tools.tf` | edit a macro, variable or world on the input line | [[Editing tools]] |
| `filexfer.tf` | copy files to and from a game's editor | [[File transfer]] |
| `rwho.tf`, `finger.tf` | who lists and finger | [[Who lists and finger]] |
| `spell.tf` | spell-check the input line | [[Spell checking]] |
| `complete.tf` | word completion keys | [[Word completion]] |
| `kbbind.tf`, `kbfunc.tf` and the `kb-` files | key bindings | [[Key bindings in scripts]] |
| `tfstatus.tf`, `activity_status.tf`, `activity_status2.tf` | the status line | [[The status line]] |
| `psh.tf`, `watch.tf`, `savehist.tf`, `relog.tf`, `color.tf` and the rest | see the page | [[Other library files]] |

The folder also holds a sample startup file called `tfrc` that you can copy as a starting point for your own.

## Built-in copies of library commands

Some of the commands `stdlib.tf` defines are plain language operations. The interpreter has its own built-in copy of each, which
behaves identically and runs faster. When `stdlib.tf` defines one of these exactly as shipped, the macro is still there (same number,
name and body, so `/list -i` shows it and `/undef` removes it), but running it runs the built-in copy. If you `/def` your own version
of the name, yours is an ordinary macro and is used instead. Because the copies are built in, these commands work even when tf-lib
is not installed.

| Group | Commands |
|---|---|
| Output | `/echo` `/_echo` `/prompt` `/substitute` |
| Doing nothing | `/true` `/false` `/:` |
| Loading | `/require` `/loaded` |
| Control | `/not` `/expr` `/for` `/toggle` |
| Words | `/first` `/rest` `/last` `/nth` `/escape` `/replace` `/split` |
| Input | `/cat` `/paste` `/_paste` |
| Time, numbers, version | `/time` `/rand` `/ver` `/vercmp` `/runtime` |
| Tests | `/ismacro` `/isvar` |
| Lists | `/listdef` `/listhook` `/listtrig` `/listgag` `/listhilite` `/listfullhilite` `/listpartial` `/listbind` |
| Removing | `/purgedef` `/purgehilite` `/purgegag` `/purgetrig` `/purgedeft` `/purgebind` `/purgehook` `/untrig` `/unhook` `/undeft` |
| Saving | `/savehilite` |
| Setting shortcuts | `/redef` `/more` `/wrap` `/isize` `/ptime` `/wrapspace` `/act` `/reply` `/background` `/bamf` `/borg` `/clearfull` `/cleardone` `/insert` `/login` `/lp` `/quiet` `/quitdone` `/sockmload` `/sub` `/nolog` `/nowrap` `/nologin` `/noquiet` |

The variables `pi` and `e` also exist from the start.

Commands that need a connection, the screen or the file system (`/world`, `/addtiny`, `/visual`, `/savedef` and others) are provided
by each client where it needs its own version. The rest of `stdlib.tf` (the trigger shorthands such as `/trig` and `/hilite`, `/send`,
the login hooks for each world type, the default file names) stays script, exactly as TinyFugue ships it.

## Compatibility

TinyFugue-compatible: the library is TinyFugue's own, loaded unchanged and in the same order. Each built-in copy is checked against
the library script it stands in for.

## See also

[[Libraries]], [[Startup files]], [[/load and related]], [[Macros]], [[Copyright and licence]]
