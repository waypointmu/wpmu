---
title: Other library files
topics: /psh, psh.tf, /watch, /unwatch, watch.tf, space_page, spc-page.tf, /changes, changes.tf, /color_off, /color_on, color.tf, /textencode, /textdecode, textencode.tf, kbstack.tf, kbregion.tf, world-q.tf, stack-q.tf, savehist.tf, relog.tf, /relog, /loadhist, self.tf, pcmd.tf, /pcmd, /pfxon, /pfxoff, /push, /pop, /enqueue, /dequeue, /save_histories, /load_histories, /save_history, /load_history
section: Library
order: 200
---
# Other library files

The smaller files of the TinyFugue library, in alphabetical order. Load one with `/require name.tf` unless it says it is loaded at
startup. The main files have pages of their own; see [[The TinyFugue library]].

## changes.tf: /changes (loaded at startup)

```
/changes [version]
```

Meant to show what changed in a TinyFugue version (the current one by default), read from a `CHANGES` file in the library folder.
The library as WaypointMU downloads it has no such file, so `/changes` reports that it cannot open it. For what changed in
WaypointMU, see the client's own release notes ([[client]]).

## color.tf: colour variables (loaded at startup)

Sets variables that hold raw terminal colour codes: `start_color_red`, `start_color_bgblue`, `start_color_brightgreen` and the
other basic and bright colours, `start_color_rgbRGB` and `start_color_bgrgbRGB` for the 6x6x6 colour cube (each of R, G, B from 0
to 5), `start_color_gray0` to `start_color_gray23`, and `end_color` to go back to normal. `/color_off` removes them all and
`/color_on` sets them again.

These are for scripts that build text containing raw escape codes. For your own highlighting, display attributes are simpler and
work the same in both clients: `/echo -aCred text`, `@{Cred}` in text. See [[Display attributes and colours]].

## kbregion.tf: cut and paste on the input line

Binds keys for marking part of the input line and copying it:

| Keys | Command | Does |
|---|---|---|
| Ctrl-X `@` | `/kb_set_mark` | set the mark at the cursor |
| Ctrl-X `<` | `/kb_copy_region` | copy the text between the mark and the cursor |
| Ctrl-X `x` | `/kb_cut_region` | copy it and delete it |
| Ctrl-X `>` | `/kb_paste_buffer` | insert the copied text at the cursor |
| Ctrl-X Ctrl-X | `/kb_exchange_point_and_mark` | swap the cursor and the mark |

```
/test input("say hello there")
/test kbgoto(4)
/kb_set_mark
% First mark set at position 4.
/test kbgoto(9)
/kb_copy_region
% Region copied into buffer.
```

The buffer now holds `hello`. A mark at the very start of the line does not count, so start a region from position 1 or later.

## kbstack.tf: put a line aside

Lets you put a half-typed line aside, type something else, and bring it back. Esc Down (`/kb_push`) saves the input line on a
stack and clears it; Esc Up (`/kb_pop`) brings back the line saved last. Give a number first (the `kbnum` prefix) to use one of
several separate stacks. Popping an empty stack says `% kb_pop: Keyboard stack 0 is empty.`

## pcmd.tf: marking a command's output

For servers that have the `OUTPUTPREFIX` and `OUTPUTSUFFIX` commands (most TinyMUD-family servers), these make the game print a
unique marker line before and after the output of one command, so a trigger can catch exactly that output.

| Command | Does |
|---|---|
| `/pcmd [-wworld] command` | send the command wrapped in markers |
| `/pfxon [-wworld]` | turn the markers on |
| `/pfxoff [-wworld]` | turn them off |
| `/pfxgen` | make new marker strings |

The markers are in the variables `outputprefix` and `outputsuffix` (for example `<pre:1:4714987698>`); `/pcmd` makes new ones after
each use. `watch.tf` and `/qmud` ([[Quoting helpers]]) are built on it.

## psh.tf: /psh

```
/psh [command]
```

Runs a command with your own login shell (the `SHELL` environment variable) instead of `/bin/sh`, as an interactive shell, so your
shell's aliases and settings apply. With no command, or when `SHELL` is `/bin/sh`, it is the same as `/sh`. Shell commands work only
in wpmu, not in the WaypointMU Client. See [[/sh and /sys]].

## relog.tf: /relog

```
/relog file [recall-options]
```

Starts logging to a file, but first writes into it the lines you have already received, as `/recall` would show them. For example
`/relog game.log 200` copies the last 200 lines and then keeps logging. See [[/log]] and [[/recall]].

## savehist.tf: keeping histories between sessions

Saves your histories to files and loads them again next time, so `/recall` and the input history reach back past a restart.

| Command | Does |
|---|---|
| `/save_histories [-l] [-g]` | save your input history, every world's history, and the local (`-l`) and global (`-g`) histories |
| `/load_histories` | load every saved history |
| `/save_history -i` (or `-l`, `-g`, `-wworld`) | save one history |
| `/load_history -i` (or `-l`, `-g`, `-wworld`) | load one history |

The files go in the folder named by `savehist_dir` (default `~/tf-hist`); set it before loading the file to use another. Each save
adds only the lines since the last save, and trims the file when it grows past the history size. The commands use shell programs
(`mkdir`, `wc`, `tail`, `chmod`), so they work only in wpmu. A common setup is `/load_histories` in your startup file and
`/save_histories` before you quit.

`/loadhist` (part of the standard library, always there) is the general form: `/loadhist [options] [file]` reads each line of a
file into a history, taking the same options as `/recordline` (`-i`, `-l`, `-g`, `-wworld`, `-t`) to choose which. Without a file
name it reads the file named by `LOGFILE`. See [[/recordline]] and [[History]].

## self.tf: /self

`/load self.tf` defines `/self`, a macro that prints its own definition: a small puzzle showing how quoting and substitution fit
together. It is not useful in play.

## spc-page.tf: Space to page

```
/load spc-page.tf
```

Makes the space bar scroll one page while output is paused at a `--More--` prompt, and type a space as usual otherwise. Only wpmu
pauses output that way; in the WaypointMU Client the window scrolls instead. See [[Screen, paging and scrolling]].

## stack-q.tf: stacks and queues of words

| Command | Does |
|---|---|
| `/push word [variable]` | put a word on the front of a list (default variable `stack`) |
| `/pop [variable]` | take the first word off and return it |
| `/enqueue word [variable]` | put a word on the end of a list (default variable `queue`) |
| `/dequeue [variable]` | take the first word off and return it |

```
/require stack-q.tf
/push apple
/push pear
/echo $(/pop)
pear
/enqueue one todo
/enqueue two todo
/echo $(/dequeue todo)
one
```

## textencode.tf: /textencode and /textdecode

`/textencode text` turns every character that is not a letter or digit into `_` followed by its character code and `_`, giving a
string that is safe as part of a variable or macro name. `/textdecode` turns it back.

```
/require textencode.tf
/echo $(/textencode hello world!)
hello_32_world_33_
/echo $[textdecode("hello_32_world_33_")]
hello world!
```

## watch.tf: /watch

```
/watch [name]
/unwatch name
/unwatch -a
```

Tells you when a player connects. Once a minute it quietly sends `WHO` to the current world (wrapped with `pcmd.tf` markers, so the
list is hidden) and, when a name you watch for appears, prints `# name has connected.` and stops watching for that name. `/watch`
alone lists the names; `/unwatch -a` clears them all. Names ignore case.

```
/require watch.tf
/watch Bob
/watch
% You are watching for: bob|
```

It needs a server with `WHO`, `OUTPUTPREFIX` and `OUTPUTSUFFIX` (TinyMUD-family servers). Each use may also print a harmless
warning about `"%1"` in an expression; the file predates that check.

## world-q.tf: jumping to worlds with new text (loaded at startup)

Keeps a queue of the worlds that have received text while in the background. Esc `w` brings the next one to the foreground; when
none is waiting it goes back to the world you were in before. `/to_active_world` does the first part only, and
`/list_active_worlds` shows the queue (`% No active worlds.` when it is empty). See [[/fg and /bg]].

## Other files in the folder

* `factoral.tf` and `hanoi.tf` are small example scripts (`rfact()`/`/ifact` compute factorials; `/hanoi n` solves the Towers of
  Hanoi by sending poses to the game).
* `cylon.tf` and `testcolor.tf` are colour demonstrations; `/load testcolor.tf` prints the colours your screen can show.
* `activity_status.tf` and `activity_status2.tf` change the status line to show the worlds with new text; see
  [[The status line]].
* `kbbind.tf`, `kbfunc.tf` and the `kb-` files set up keys; see [[Key bindings in scripts]].
* `local-eg.tf` is an example `local.tf`, and `tfrc` an example startup file; see [[Startup files]].

## Compatibility

TinyFugue-compatible: these are TinyFugue's library files, unchanged.

## See also

[[The TinyFugue library]], [[Key bindings in scripts]], [[History]], [[Display attributes and colours]]
