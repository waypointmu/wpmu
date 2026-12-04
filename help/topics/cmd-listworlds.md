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
/listworlds -g
```

## Options

| Option | Meaning |
|---|---|
| `-s` | names only, one per line (handy in scripts) |
| `-c` | the commands that would define each world again, passwords included |
| `-u` | also list temporary `(unnamedN)` worlds |
| `-Sfield` | sort by `name` (the default), `type`, `host`, `port` or `character`; `-S-` keeps definition order. The first letters are enough |
| `-Ttype` | only worlds whose type matches this pattern |
| `-g` | wpmu: open the world manager instead of listing (alone, no other options) |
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

## The world manager

`/listworlds -g` opens wpmu's world manager over the output: your worlds in a list (a dot marks the ones you are connected to) with buttons to **Connect**, **Add**, **Edit**, **Delete** and **Save**. The keys: arrows choose, Enter connects, `a` adds, `e` edits, `d` deletes (after asking), `s` saves, Esc closes; the mouse clicks rows and buttons, a double click connects, and the wheel scrolls. **Save** writes every world to your world file, as [[/saveworld]] does. See [[The world form and manager]].

## Details

* Option values are written straight after the letter: `-Sport`, `-Ttiny`, `-mregexp`. A word after a lone `-S` is taken as the name pattern.
* `name` is a pattern for the world name. Names and sorting ignore case.
* `DEFAULT`, if you defined it, is listed like any other world.
* `-c` prints what [[/saveworld]] writes.
* Returns the number of worlds listed.

## Compatibility

TinyFugue-compatible. `-g` is wpmu's own (TinyFugue has no `-g`).

## See also

[[The world form and manager]], [[/addworld]], [[/listsockets]], [[/saveworld]], [[Patterns]], [[World and connection functions]]
