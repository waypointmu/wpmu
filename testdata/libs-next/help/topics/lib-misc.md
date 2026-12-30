---
title: Other library files
topics: /psh, psh.tf, /watch, /unwatch, watch.tf, space_page, spc-page.tf, /changes, changes.tf, /color_off, /color_on, color.tf, /textencode, /textdecode, textencode.tf, kbstack.tf, kbregion.tf, world-q.tf, stack-q.tf, savehist.tf, relog.tf, /relog, /loadhist, self.tf, pcmd.tf, /pcmd, /pfxon, /pfxoff, /push, /pop, /enqueue, /dequeue, /save_histories, /load_histories, /save_history, /load_history
section: Library
order: 200
---
# Other library files

The smaller files of the script library, in alphabetical order. Files marked "on first use" need nothing from you; load the others
with `/require name.tf`. The main files have pages of their own; see [[The script library]].

## kbregion.tf: cut and paste on the input line

Load it with `/require kbregion.tf`. It binds keys for marking part of the input line and copying it:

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

## /psh

```
/psh [command]
```

Runs a command with your own login shell (the `SHELL` environment variable) instead of `/bin/sh`, so your shell's aliases and
settings apply. It is part of the standard library. Shell commands work only in wpmu, not in the WaypointMU Client. See
[[/sh and /sys]].

## relog.tf: /relog

```
/relog file [recall-options]
```

Starts logging to a file, but first writes into it the lines you have already received, as `/recall` would show them. For example
`/relog game.log 200` copies the last 200 lines and then keeps logging. See [[/log]] and [[/recall]].

## Keeping history between sessions

TinyFugue's `savehist.tf` is not included: keeping history is the client's job. `/require savehist.tf` only says it was removed.

## stack-q.tf: stacks and queues of words

Loaded on first use.

| Command | Does |
|---|---|
| `/push word [variable]` | put a word on the front of a list (default variable `stack`) |
| `/pop [variable]` | take the first word off and return it |
| `/enqueue word [variable]` | put a word on the end of a list (default variable `queue`) |
| `/dequeue [variable]` | take the first word off and return it |

```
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

Loaded on first use; any alphabet works.

`/textencode text` turns every character that is not a letter or digit into `_` followed by its character code and `_`, giving a
string that is safe as part of a variable or macro name. `/textdecode` turns it back.

```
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
/watch Bob
/watch
% You are watching for: bob|
```

It needs a server with `WHO`, `OUTPUTPREFIX` and `OUTPUTSUFFIX` (TinyMUD-family servers). Names are matched whole.

## world-q.tf: jumping to worlds with new text (loaded at startup)

Keeps a queue of the worlds that have received text while in the background. Esc `w` brings the next one to the foreground; when
none is waiting it goes back to the world you were in before. `/to_active_world` does the first part only, and
`/list_active_worlds` shows the queue (`% No active worlds.` when it is empty). See [[/fg and /bg]].

## Other files

* `activity_status.tf` and `activity_status2.tf` change the status line to show the worlds with new text; see
  [[The status line]].
* `kbbind.tf`, `kbfunc.tf` and the `kb-` files set up keys; see [[Key bindings in scripts]].

TinyFugue's `changes.tf`, `color.tf`, `kbstack.tf`, `spc-page.tf`, `self.tf`, `rwho.tf`, `finger.tf`, `spell.tf` and its example
files are not included, so there is no `/color_on` or `/color_off`. Colour your own text with display attributes (`/echo -aCred text`): [[Display attributes and colours]].

## Compatibility

These commands behave as TinyFugue's do, except where this page says otherwise.

## See also

[[The script library]], [[Key bindings in scripts]], [[History]], [[Display attributes and colours]]
