---
title: Quoting helpers
topics: quoter, quoter.tf, /qdef, /qmac, /qworld, /qtf, /qsh, /qmud, /qfile
section: Library
order: 60
---
# Quoting helpers

`quoter.tf` sends things to the game so that other players can see them: one of your macros, a file, a world definition, or the
output of a command. Each line goes out with a prefix in front of it, by default `:|` (on most games `:` poses, so the room sees
your name followed by `| ` and the line). Load it with:

```
/require quoter.tf
```

## Usage

```
/qdef [prefix] name        a macro's definition
/qmac [prefix] name        a macro, as written in your files
/qworld [prefix] name      a world's definition
/qfile [prefix] file       every line of a file
/qtf command               a client command and its output
/qsh command               a shell command and its output
/qmud command              a game command and its output
```

## Examples

```
/def greet = :waves
/qdef greet
```

sends the line `:| /def greet = :waves` to the game. With a prefix of your own:

```
/qdef say greet
```

sends `say /def greet = :waves`. The prefix is everything before the last word, so it can be several words, for example
`/qfile page Bob = notes.txt` pages each line of `notes.txt` to Bob.

```
/qtf /ver
```

sends a first line that shows the command, then one line for each line `/ver` printed, each with the prefix.

## The commands

| Command | Sends | Prefix variable |
|---|---|---|
| `/qdef` | the macro as `/list` shows it (`/def ... = body`) | `qdef_prefix` |
| `/qmac` | the lines of the `/def` in your files that defines the macro, as you wrote them | `qmac_prefix` |
| `/qworld` | the world's `/listworlds` line | `qworld_prefix` |
| `/qfile` | each line of the file | `qfile_prefix` |
| `/qtf` | the command, then each line of its output | `qtf_prefix` |
| `/qsh` | the shell command, then each line of its output | `qsh_prefix` |
| `/qmud` | the command, then each line the game sends back for it | `qmud_prefix` |

Set a prefix variable to change that command's default prefix, for example `/set qdef_prefix=say` (an explicit prefix on the
command line still wins).

## Details

* `/qmac` looks for the definition in your startup file (`~/.tfrc`), in the `.tf` files and `tiny.` files of the current folder,
  and in the `.tf` files of the library folder and of the folders in `TFPATH`. It uses the shell and the `awk` program to search.
* `/qsh` and `/qmac` run shell programs, so they work only where shell commands are available (in wpmu, not in the WaypointMU
  Client).
* `/qmud` sends a game command and quotes what comes back to the same world, prefixed with the world name and the command. It
  relies on the game's `OUTPUTPREFIX` and `OUTPUTSUFFIX` commands (most TinyMUD-family servers have them) to know where the output
  starts and ends; see `pcmd.tf` in [[Other library files]].
* Everything is sent with `/send` and `/quote`, so you must be connected; otherwise you get `% Not connected.`

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name.

## See also

[[/quote]], [[/send]], [[/list]], [[Other library files]], [[The script library]]
