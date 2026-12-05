---
title: Configuration and startup files
topics: gtf-config, gtf-configuration, tfrc-gtf, wpmu-config, wpmu-configuration
section: Using the client
order: 80
only: tui
---
# Configuration and startup files

wpmu has no settings screen. You configure it with variables and commands, and you keep the ones you want in a startup file that wpmu reads every time it starts.

## Variables

A setting is a variable. `/set name=value` changes it at once (no spaces around the `=`), `/set name` shows it, and `/set` alone lists them all. In text and expressions a variable is written `%name`. wpmu re-reads its own settings (the `squatter_*` and `cmcp_*` families and the screen and wrapping variables) after every command, so a change takes effect immediately.

```
/set more=on                  pause output a screenful at a time
/set isize=2                  a two-line input window
/set wrap=off                 do not wrap long lines
```

Variables are not saved by themselves. To keep a setting, put its `/set` line in your startup file. `/save file` writes your macros to a file, and `/saveworld` writes your worlds — [[Worlds]].

## Your startup files

When wpmu starts (unless you gave `-f`) it loads two startup files, after the libraries. First TinyFugue's own, the first of these that exists:

```
~/.tfrc     ~/tfrc     ./.tfrc     ./tfrc
```

then the startup file that wpmu and the WaypointMU Client share, `~/.wpmurc`. On Windows the first is `%USERPROFILE%\.tfrc` (or `tfrc`) and the shared one is `%APPDATA%\WaypointMU\wpmurc.tf`. When the shared file does not exist yet, wpmu creates it as a starter made only of comments (examples you can uncomment), so it changes nothing until you edit it. A `~/.gtfrc` from before wpmu was renamed is read in its place, and no starter is made, until you rename it.

Both clients read the shared file, so a block meant for one of them is guarded with the read-only variable `wpmu_front`, which is `tui` in wpmu and `gui` in the WaypointMU Client (and unset in TinyFugue itself, which skips the block). Lua and JavaScript see it as `wpmu.front`.

```
/if (wpmu_front =~ "tui") /set visual=on%; /endif
```

The file is an ordinary script: one command per line, with the same syntax you type at the input line. A typical file:

```
; ~/.tfrc
/set more=on
/set isize=2
/def -t'* tells you *' tellhi = /echo -aBCred >> %{*}
```

`Ctrl-X Ctrl-R` reloads `~/.tfrc` while wpmu runs.

## Settings for every user of an installed copy

The standard library ends by loading a file called `local.tf` from its own folder (`%TFLIBDIR`, the `tf` folder inside the library), after everything else and before your startup file. It is meant for commands every user of a shared install should get, and it is normally empty. An update or a reinstall replaces the library folder but carries your `local.tf` over (the one in the `tf` folder, and one at the top of the library folder if you have it). Packages (`.deb`, `.rpm`) do not own the file and leave it alone. For your own settings use `~/.tfrc`.

## wpmu's own settings folder: ~/.wpmu

Things wpmu writes itself live in its data folder, `~/.wpmu` (on Windows `%APPDATA%\WaypointMU`; the environment variable `WPMU_HOME` names another): `config.json` (update settings), the world list `worlds.tf`, saved layouts in `layouts/`, console protocol data in `cmcp/`, downloaded libraries in `libs/`, the squatter's certificate and paired devices in `squatter/`. The WaypointMU Client uses the same folder. The full list is in [[Files and folders]].

## Where settings come from, in order

1. cairn-tf, WaypointMU's own TF library, which checks the other libraries and asks about missing ones;
2. the TinyFugue library, the panel keys and wpmu's own library;
3. the saved worlds;
4. your startup files (`~/.tfrc`, then `~/.wpmurc`);
5. commands given with `-c` on the command line;
6. the world you named, if any, which is connected last.

[[How the clients start]] has the details, the start options (`--safe`, `--no-stdlib`, `--no-rc`, `--no-ext`, `--stdlib=<path>`) and how to repair a start that goes wrong.

So a `/set` in `~/.tfrc` can be overridden by a `-c` option, and everything is in place before the connection is made.

See also: [[Command line and environment]], [[wpmu variables]], [[The scripting language]].
