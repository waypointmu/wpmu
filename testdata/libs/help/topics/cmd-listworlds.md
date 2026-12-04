---
title: /listworlds
topics: /listworlds
section: Commands
order: 100
---
# /listworlds

Lists the worlds you have defined.

## Usage

```
/listworlds [-cus] [-mstyle] [-Sfield] [-Ttype] [name]
```

## Options

| Option | Meaning |
|---|---|
| `-s` | names only, one per line (handy in scripts) |
| `-c` | the commands that would define each world again, passwords included |
| `-u` | also list temporary `(unnamedN)` worlds |
| `-Sfield` | sort by `name` (the default), `type`, `host`, `port` or `character`; `-S-` keeps definition order. The first letters are enough |
| `-Ttype` | only worlds whose type matches this pattern |
| `-mstyle` | how `name` and `-T` match: `simple`, `glob` or `regexp` (default `%matching`) |

## Examples

```
/addworld -Ttiny Cave cave.example.org 4201
/addworld -Ttiny -x Hub bob swordfish hub.example.org 4000
/addworld -Ttelnet Library library.example.org 23
/listworlds -s -Ttiny
/listworlds -s -Sport
/listworlds -c Cave
```

```
Cave
Hub
Library
Hub
Cave
/test addworld("Cave", "tiny", "cave.example.org", "4201")
```

Plain `/listworlds` prints a table with the columns NAME, TYPE, HOST and PORT, as wide as the screen. Passwords are not shown in the table.

A loop over your worlds:

```
/def showworlds = /let w=$(/listworlds -s)%; /echo worlds: %w
```

## Details

* Option values are written straight after the letter: `-Sport`, `-Ttiny`, `-mregexp`. A word after a lone `-S` is taken as the name pattern.
* `name` is a pattern for the world name. Names and sorting ignore case.
* `DEFAULT`, if you defined it, is listed like any other world.
* `-c` prints what [[/saveworld]] writes.
* Returns the number of worlds listed.

## Compatibility

TinyFugue-compatible.

## See also

[[/addworld]], [[/listsockets]], [[/saveworld]], [[Patterns]], [[World and connection functions]]
