---
title: History
topics: history
section: Scripting language
order: 160
---
# History

The client remembers the lines you type and the lines it shows, so you can bring them back: with keys while typing, with
[[/recall]] to see them again, and from scripts. There are four kinds of history.

| history | what it holds | default size | option |
|---|---|---|---|
| input | lines you typed | 100 | `-i` |
| world | lines received from one world (one history per world) | `%histsize` (1000) | `-w world` |
| local | the client's own output: messages, `/echo`, errors | 100 | `-l` |
| global | everything shown: all worlds and local lines together | 1000 | `-g` |

Commands that read history ([[/recall]], [[/recordline]], [[/histsize]], [[/log]]) take one of these options. Without one, `/recall`
uses the current world's history (the global one when there is no world).

Every line is numbered as it is recorded. Numbers keep counting when old lines drop off the end, so a number always means the same
line, and each line keeps the time it arrived.

## Looking back with /recall

```
/recall 20                  the last 20 lines from this world
/recall -l 2                the last 2 local lines
/recall 200 *treasure*      of the last 200 lines, those that match
/recall -l #3               the last 3 local lines, numbered
/recall -i 10               your last 10 typed lines
/recall -g 0:30             everything shown in the last half hour
```

With three local lines recorded, `/recall -l #3` shows:

```
================ Recall start ================
1: The dragon breathes fire.
2: A goblin waves.
3: The dragon sleeps.
================= Recall end =================
```

The markers appear only when the output goes to your screen, not when a script captures it. A range can be a count (`20`), one line
counted back from the end (`/recall -- -5`: `--` ends the options first), line numbers (`100-150`, `100-`), a count of matching lines (`/5 *dragon*`: the last five that
match), or a time (`0:30` is the last thirty minutes, `9:00-10:00` a period of the day). Options add time stamps (`-t`), context
lines around matches (`-A`, `-B`, `-C`), choose the pattern style (`-m`), invert the match (`-v`) or pick lines by their
attributes (`-a`). All of it is on the [[/recall]] page.

Gagged lines are kept in history too; `/recall` shows them only when you ask for gagged lines (`-ag`) or `%gag` is off.

## Adding and keeping lines out

* A trigger, hilite or echo with the `G` attribute keeps its line out of history: `/def -agG -t"*spam*"` hides spam and does not
  remember it either ([[Display attributes and colours]]).
* [[/recordline]] adds a line of your own to a history, with attributes if you like:
  `/recordline -l -aCred Note to self`.
* A line you type while the game has turned echo off (a password prompt) is never kept: not in the input history, not in an
  input log (`/log -i`), and `%kecho` does not show it. A `^old^new` line typed then is sent as typed. TinyFugue keeps such a
  line, hidden, and logs it; WaypointMU does not, on purpose.

## The input history while typing

Up and Down step through the lines you typed, and Ctrl-R searches back. Esc p and Esc n search backward and forward for a line that
starts with what you have typed so far, and Esc < and Esc > jump to the oldest and newest line. A line identical to the one
before it is recorded once. These keys are bindings to [[/dokey]] actions (`recallb`, `recallf`, `searchb`, `searchf`, `recallbeg`, `recallend`), so you
can move them: [[Key bindings in scripts]].

A line of the form `^old^new` repeats the most recent typed line that contains `old`, with its first `old` replaced by `new`:

```
say hello there
^hello^goodbye
```

sends `say goodbye there`. If no line contains `old` you get `% No match.`

## Sizes

```
/histsize -i                show the input history's size
/histsize -l 500            make the local history hold 500 lines
/set histsize=5000          size of world histories made from now on
```

`%histsize` is used when a world's history receives its first line; `/histsize -w world n` resizes one that exists. Shrinking a
history drops its oldest lines.

## In each client

* **wpmu**: the history keys work on the input history described here, and Page Up and Page Down scroll the output window, which is
  separate from these histories ([[Screen, paging and scrolling]]).
* **The WaypointMU Client**: every line you type is recorded in the input history, so `/recall -i` and `^old^new` work. The input
  box's own Up and Down and its history browser (Ctrl-R) keep the window's own list of what you typed per tab. Its output window
  has its own scrollback and search.

TinyFugue's savehist.tf is not included: keeping history between sessions is the client's job, not a script's. `/require
savehist.tf` only says so. To copy recalled lines into a log, use `/relog` ([[Other library files]]).

## Compatibility

The four histories, line numbering, `/recall`, `/recordline`, `/histsize` and `^old^new` are TinyFugue-compatible.

## See also

[[/recall]], [[/recordline]], [[/histsize]], [[/log]], [[/limit and /unlimit]], [[Key bindings in scripts]], [[keys]]
