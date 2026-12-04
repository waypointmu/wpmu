---
title: /quote
topics: /quote
section: Commands
order: 100
---
# /quote

Feed lines from a file, a shell command, a WaypointMU command or your history into the game (or the screen, or the command line), one line at a time.

## Usage

```
/quote [options] [prefix] 'file
/quote [options] [prefix] !shell-command
/quote [options] [prefix] `command
/quote [options] [prefix] #recall-arguments
```

The first `'`, `!`, `` ` `` or `#` in the arguments says where the lines come from. Text before it is the prefix, put in front of every line.

## Options

| Option | Meaning |
|---|---|
| `-ddisp` | What to do with each line: `-dsend` sends it to the world, `-decho` shows it on your screen, `-dexec` runs it as if you had typed it. Without `-d`, lines are sent; with a prefix they are run as typed (so a prefix like `say ` still reaches the game, and a prefix like `/echo ` runs a command). |
| `-time` | Wait this long between lines (seconds, or `h:m` / `h:m:s`). The default is `%ptime`. |
| `-S` | Synchronous: handle every line now, before the next command runs. |
| `-P` | Handle one line each time a prompt arrives (ordinary lines do not count). With `%lpquote` on, every `/quote` works this way. |
| `-w[world]` | Send the lines to this world instead of the current one. |

## Sources

| Source | Lines |
|---|---|
| `'file` | Each line of the file. A relative name is looked for as `/load` looks for files. |
| `!command` | The output of a shell command (run with `sh`), standard output and error together. |
| `` `command `` | The output of a WaypointMU command, such as `` `/listworlds `` or `` `/ps ``. |
| `#arguments` | The lines `/recall` would show with those arguments, such as `#-i 5` (your last five input lines) or `#-wmud 10` ([[/recall]]). |

## Examples

Paste a text file into the game, one line a second:

```
/quote 'notes.txt
```

Show a shell command's output on your screen, now:

```
/quote -S -decho !echo one; echo two
one
two
```

Say each line of a file, with a prefix:

```
/quote -S say 'greetings.txt
```

Put each of your worlds' definitions on the screen with a label:

```
/quote -S -decho World: `/listworlds -s
```

## Details

* Without `-S`, `/quote` reads all the lines at once, starts a background process that hands them out at the chosen pace, and returns its process number. `/ps` lists it and `/kill` stops it early. It ends by itself after the last line.
* With `-S`, `/quote` returns the shell's exit status for a `!` source (0 means success) and 1 otherwise.
* A line run with `-dexec` (or because of a prefix) is run as typed: it is not expanded again, so `%` and `$[...]` in the text arrive unchanged.
* Reading a file is refused under `/restrict file`; running a shell command under `/restrict shell`.
* A missing file prints `No such file or directory` and returns 0. A `#` source whose `/recall` fails (bad arguments, or no lines) makes `/quote` return 0.

## Compatibility

TinyFugue-compatible for files, shell commands, command output and history, with these differences:

* A suffix after the source is not supported, and `-s` options are accepted but ignored.
* `-w` names the world lines are sent to; it does not change the current world for `-dexec` lines.

## See also

[[/repeat]], [[/ps]], [[/kill]], [[/sh and /sys]], [[/paste]], [[Files and streams]], [[Timers and processes]]
