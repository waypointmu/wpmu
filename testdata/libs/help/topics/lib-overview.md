---
title: The script library
topics: library, lib, stdlib, stdlib.tf, gtflib, standard library, local.tf, library files, TinyFugue library, The TinyFugue library, tf-lib
section: Library
order: 1
---
# The script library

Many of the commands you use every day (`/trig`, `/hilite`, `/addtiny`, the status line fields, the default key bindings) are not
built into the scripting engine. They come from **gtflib**, its standard library: a folder of script files written in the TF
language. It is part of the program, so there is nothing to download, and it behaves as TinyFugue's library does except where
noted in these pages.

## What is loaded at startup

Before any of your own files, both clients load `stdlib.tf`. It defines the everyday commands and loads the files they need. Some
files are read only when you first use one of their commands (aliases, `/at`, mapping, word lists, quoting, `/watch`, file
transfer), so there is nothing for you to do. Last, `stdlib.tf` loads `local.tf` from its own folder, if there is one. Then
WaypointMU's additions load, and then your [[Startup files]].

Your own `/def` of a name replaces the library's, and `/list -i name` shows how one is written. To replace a whole file, put your
copy in `~/.wpmu/lib/gtflib/`: it is found before the program's.

## Loading the optional files

A few files are loaded only when you ask. Use `/require`, which loads a library file once:

```
/require textutil.tf
/require tintin.tf
```

`/load` would load the file again every time.

| File | What it gives you | Page |
|---|---|---|
| `textutil.tf`, `grep.tf` | grep, head, word count and other text filters | [[Text utilities]] |
| `tr.tf`, `textencode.tf` | translate characters, encode text (on first use) | [[Text utilities]] |
| `lisp.tf`, `stack-q.tf` | word lists, stacks and queues (on first use) | [[List utilities]] |
| `alias.tf` | `/alias` (on first use) | [[Aliases]] |
| `tick.tf` | a countdown for games with regular ticks | [[Tick timers]] |
| `at.tf` | run a command at a clock time (on first use) | [[Running commands at a time]] |
| `quoter.tf`, `pcmd.tf` | send macros, files or command output to the game | [[Quoting helpers]] |
| `map.tf`, `spedwalk.tf` | record a path, walk it back, speedwalking | [[Mapping and speedwalking]] |
| `tintin.tf` | TinTin-style command names | [[TinTin-style commands]] |
| `tools.tf` | edit a macro, variable or world on the input line | [[Editing tools]] |
| `filexfer.tf` | copy files to and from a game's editor | [[File transfer]] |
| `completions.tf`, `complete.tf` | word completion, off until `/completions on` | [[Word completion]] |
| `kb-tf.tf`, `kb-emacs.tf`, `kb-bash.tf`, `kbregion.tf` | other key bindings | [[Key bindings in scripts]] |
| `activity_status.tf`, `activity_status2.tf` | the status line | [[The status line]] |
| `watch.tf`, `relog.tf` and the rest | see the page | [[Other library files]] |

TinyFugue's `rwho.tf`, `finger.tf`, `spell.tf`, `color.tf`, `spc-page.tf` and `kbstack.tf` are not included, and `savehist.tf`
only says that it was removed.

## Compatibility

TinyFugue scripts are meant to run unchanged. The differences people notice are the default keys ([[keys]]), completion being off
until asked for, and the files listed above that are not included. See [[TinyFugue compatibility]].

## See also

[[Startup files]], [[/load and related]], [[Macros]], [[Copyright and licence]]
