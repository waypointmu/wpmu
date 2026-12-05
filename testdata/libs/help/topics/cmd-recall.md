---
title: /recall
topics: /recall
section: Commands
order: 100
---
# /recall

Shows lines again from a history: what a world sent, what the client printed, or what you typed. You can pick lines by count, by line number, by time and by pattern.

## Usage

```
/recall [options] [#]range [pattern]
```

## Options

| Option | Meaning |
|---|---|
| `-wworld` | that world's history; plain `-w` is the current world's |
| `-l` | local history: the client's own messages |
| `-g` | global history: every world and the client's messages together |
| `-i` | input history: the lines you typed |
| `-t[format]` | put a time stamp before each line; the format is as for `ftime()`, default `%time_format` in brackets |
| `-v` | show the lines that do not match the pattern |
| `-q` | no "Recall start" and "Recall end" lines |
<!-- tui -->
| `-aattrs` | suppress these attributes in what is shown: `-aB` bold, `-au` underline, `-ar` reverse, `-ai` italic, `-ah` the hilite, `-aCred` every foreground colour, `-aCbgblue` every background colour, `-ax` all of them (wpmu: the plain text); `-ag` shows gagged lines |
<!-- gui -->
| `-aattrs` | also show lines with these attributes; `-ag` shows gagged lines |
<!-- end -->
| `-mstyle` | the pattern style: `simple`, `glob` or `regexp` (default `%matching`) |
| `-An`, `-Bn`, `-Cn` | add n lines of context after, before, or around each match |

Only one of `-w`, `-l`, `-g` and `-i` may be given. Without any, `/recall` uses the current world's history, or the global history when there is no current world.

## Ranges

| Range | Lines |
|---|---|
| `x` | the last x lines |
| `/x` | the last x lines that match the pattern |
| `x-y` | line x through line y |
| `x-` | line x to the end |
| `- -y` | the single line y lines back (the extra `-` stops `-y` being read as an option) |
| `0:30` | the last 30 minutes (a time is hours:minutes[:seconds]) |
| `9:00-10:30` | between those clock times today (or yesterday, for a time not yet reached) |

A `#` just before the range numbers the lines.

## Examples

```
/recordline -g Kite says, "Hello."
/recordline -g Bob waves.
/recordline -g Kite whispers, "meet me at the dock"
/recordline -g Ann says, "Bye."
/recall -g 2
/recall -g -q /1 Kite*
/recall -g -q #1-2
```

```
================ Recall start ================
Kite whispers, "meet me at the dock"
Ann says, "Bye."
================= Recall end =================
Kite whispers, "meet me at the dock"
1: Kite says, "Hello."
2: Bob waves.
```

More:

```
/recall 200 *treasure*      matches among the last 200 lines
/recall -wHub 30            30 lines of another world
/recall -i 10               your last 10 commands
/recall -C2 /1 *dragon*     the latest dragon line, with context
/recall -t 0:10             the last ten minutes, time-stamped
```

## Details

* The pattern is matched against each line in the chosen style ([[Patterns]]). A range and a pattern together mean "within the range, the lines that match".
<!-- tui -->
* On the screen the lines come back with the colours and attributes they were shown with (a trigger's hilite included), as in TinyFugue 5; wpmu keeps them for the last 5000 styled lines, and an older line is recalled plain. Inside `$(...)`, ``/quote `/recall`` or a file the lines are plain text.
<!-- end -->
* The start and end markers appear only when the output goes to the screen, not inside `$(...)` or into a file.
* Gagged lines are left out while `%gag` is on, unless you ask for them with `-ag`.
* Context groups are separated by a `--` line.
* Line numbers keep counting from the start of the session, even after old lines have dropped out of the history.
* In a typed command, write a literal `%` in a `-t` format as `%%`: `/recall -t%%H:%%M 20`.
* Returns the number of lines shown.
* In the WaypointMU Client, its History browser searches the same kinds of history in a window.

## Compatibility

TinyFugue-compatible.

## See also

[[History]], [[/recordline]], [[/histsize]], [[/limit and /unlimit]], [[/log]], [[Time functions]]
