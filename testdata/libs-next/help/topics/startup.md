---
title: Startup files
topics: startup, initialization, invocation, command line, commandline, config, configuration, customization, customizing, tfrc, .tfrc, tinytalk, .tinytalk, rc-files, wpmurc
section: Start here
order: 60
---
# Startup files

A startup file is a script the client runs every time it starts. It is where your settings, macros, triggers and worlds belong, so
they are there in every session. You configure WaypointMU mostly with commands and variables, and the startup file is how you keep
them.

## Which files

| file | read by | on Windows |
|---|---|---|
| `~/.tfrc` (or `~/tfrc`, `./.tfrc`, `./tfrc`: the first that exists) | wpmu only, first | `%USERPROFILE%\.tfrc` or `%USERPROFILE%\tfrc` |
| `~/.wpmurc` | both clients | `%APPDATA%\WaypointMU\wpmurc.tf` |
| `~/.wpmu/clientrc` | the WaypointMU Client only, after `~/.wpmurc` | `%APPDATA%\WaypointMU\clientrc.tf` |

* wpmu reads TinyFugue's own startup file first, so an existing TinyFugue setup works unchanged, then the shared `~/.wpmurc`.
* The WaypointMU Client reads the shared `~/.wpmurc`, then its own `clientrc`. It **never reads `~/.tfrc`**. To use your TinyFugue
  file there too, put `/load ~/.tfrc` in `clientrc`.
* A missing `~/.wpmurc` (and, in the WaypointMU Client, a missing `clientrc`) is created the first time as a **starter**: examples
  only, every line a comment, so it changes nothing until you edit it.
* A `~/.gtfrc` from before wpmu got its name is read by wpmu in place of `~/.wpmurc`, with a note asking you to rename it.
* Older TinyFugue file names such as `~/.tinytalk` are not read; rename the file or `/load` it from a startup file.

## What goes in one

A startup file is an ordinary script: one command per line, as you would type it. A line starting with `;` is a comment, and a line
ending in `\` continues on the next.

```
; ~/.wpmurc
/set isize=2
/set kecho=on
/def -t'* tells you: *' -aBCcyan tellhi
/def -F -hCONNECT greet = /echo -aB Connected to ${world_name}.
/addworld mygame Alice secret game.example.org 4201
/load ~/mytriggers.tf
```

Variables are not saved by themselves: put a `/set` line in a startup file for every setting you want to keep. `/save` writes your
macros to a file you can `/load` from here ([[/save and related]]), and `/saveworld` keeps your worlds in the world file, which both
clients load on their own ([[Worlds]]).

To apply a setting to every game as it connects, use a `CONNECT` hook, as above. `-F` lets several such hooks all run.

## One file for both clients

Both clients set the read-only variable `wpmu_front` before any startup file runs: `tui` in wpmu, `gui` in the WaypointMU Client. A
block meant for one of them can test it; stock TinyFugue leaves it unset and skips the block.

```
/if (wpmu_front =~ "tui") /set visual=on%; /endif
/if (wpmu_front =~ "gui") /echo Hello from the desktop%; /endif
```

Lua and JavaScript see the same value as `wpmu.front`.

## What happens at startup

The start is written in TF, in WaypointMU's own library cairn-tf; [[How the clients start]] has the whole order. In short, in both
clients:

1. the libraries are checked, and you are asked once about a missing one;
2. the TinyFugue library (tf-lib) and its `local.tf` are loaded, and in wpmu the panel keys and wpmu's own library;
3. the saved worlds are loaded (in wpmu, the macro `gtf_startup` from wpmu's own library does this);
4. your startup files run: in wpmu `~/.tfrc` (or its alternatives), `~/.wpmurc` and the per-world settings `/worldset` saved; in
   the WaypointMU Client `~/.wpmurc`, then `clientrc`;
5. extensions start, wpmu runs the commands given with `-c` and connects to the world or address named on the command line, and the
   `WPMU_BOOT_DONE` hook runs.

So a `/set` in a startup file can be overridden by a `-c` command in wpmu, and everything is in place before the first connection.

Without cairn-tf (not installed, or `--no-stdlib`) wpmu starts in TinyFugue's order instead: tf-lib, wpmu's own library, your startup
files, then the world file (`gtf_startup`: `/undef gtf_startup` in `~/.tfrc` turns that step off).

`local.tf`, in the library's own folder, is for settings every user of a shared installation should get; it is normally empty, and an
update keeps it. Your own settings belong in your startup files.

## Running wpmu from a shell

```
wpmu [-L<dir>] [-f[file]] [-c<cmd>] [-nlq] [-v] [world | host port]
wpmu --safe|--no-stdlib|--no-rc|--no-ext|--stdlib=<path> ...
```

| option | what it does |
|---|---|
| `world` | connect to this saved world once started |
| `host port` | connect to this address, as `/connect host port` does |
| `-f` | do not read the startup files, the per-world settings or the world file |
| `-f<file>` | read `<file>` instead of the startup files |
| `-c<cmd>` | run a command after the startup files; repeat for more |
| `-n` | do not connect |
| `-l` | connect without logging in |
| `-q` | log in quietly |
| `-L<dir>` | use the TinyFugue library in `<dir>` ([[Libraries]]) |
| `--safe`, `--no-stdlib`, `--no-rc`, `--no-ext`, `--stdlib=<path>` | start options for repairs and development: [[How the clients start]] |
| `-v` | print the version and exit |
| `--fetch-libs` | download missing libraries ([[Libraries]]) |
| `--libs` | list the libraries and where each is found |

The letters `n`, `l` and `q` can be combined: `wpmu -nq`. For example:

```
wpmu -c'/set more=on' mygame
```

The environment variable `WPMU_HOME` moves the data folder (`~/.wpmu`) elsewhere, for a portable copy. [[client]] has the rest of
the options of the client you use.

## Reloading

In wpmu, Ctrl-X Ctrl-R loads `~/.tfrc` again. In either client, `/load ~/.wpmurc` reloads the shared file. Loading a file again
redefines what it defines; anything you removed from it stays defined until you `/undef` it or restart.

See also: [[How the clients start]], [[/load and related]], [[Variables]], [[Hooks]], [[The TinyFugue library]], [[Libraries]].
