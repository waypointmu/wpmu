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
<!-- tui -->
```
/listworlds -g
```
<!-- gui -->
```
/listworlds -g
```
<!-- end -->

## Options

| Option | Meaning |
|---|---|
| `-s` | names only, one per line (handy in scripts) |
| `-c` | the commands that would define each world again, passwords included |
| `-u` | also list temporary `(unnamedN)` worlds |
| `-Sfield` | sort by `name` (the default), `type`, `host`, `port` or `character`; `-S-` keeps definition order. The first letters are enough |
| `-Ttype` | only worlds whose type matches this pattern |
<!-- tui -->
| `-g` | open the world manager instead of listing (alone, with no other options) |
<!-- gui -->
| `-g` | open the world manager instead of listing (alone, with no other options) |
<!-- end -->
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

<!-- tui -->
## The world manager

`/listworlds -g` opens wpmu's world manager over the output: your worlds in a list (a dot marks the ones you are connected to) with buttons to **Connect**, **Add**, **Edit**, **Delete** and **Save**. The keys: arrows choose, Enter connects, `a` adds, `e` edits, `d` deletes (after asking), `s` saves, Esc closes; the mouse clicks rows and buttons, a double click connects, and the wheel scrolls. **Save** writes every world to your world file, as [[/saveworld]] does. See [[The world form and manager]].
<!-- gui -->
## The world manager

`/listworlds -g` opens the WaypointMU Client's World manager on your world list, as Ctrl-O does, and so does `/listworlds` typed
alone (the manager shows far more than the text list; `/listworlds -s` or any other option prints TinyFugue's list, and a script
that runs `/listworlds`, in a macro, a trigger or `$(...)`, always gets the text): connect, add, edit, duplicate and delete worlds there, and they are saved for you. In a tab attached from a relay it opens this window's manager. When TinyFugue's `WORLDFILE` names another file than the client's own `worlds.tf`, the manager also offers **Save to** that file (see [[/addworld]]).

The manager's list is one tree: your **Local** groups, then one group per paired relay showing the worlds defined on that relay, live, in the relay's own groups. A relay's worlds are edited on the relay from there when this device is the relay's admin, and only connected otherwise; a local group may hold shortcuts to them. See [[The World manager]].
<!-- end -->

## Details

* Option values are written straight after the letter: `-Sport`, `-Ttiny`, `-mregexp`. A word after a lone `-S` is taken as the name pattern.
* `name` is a pattern for the world name. Names and sorting ignore case.
* `DEFAULT`, if you defined it, is listed like any other world.
* `-c` prints what [[/saveworld]] writes.
* Returns the number of worlds listed.
<!-- tui -->
* `-g` comes from cairn-gtf's `/listworlds` macro (`cairn-worlds.tf`); the built-in `/@listworlds` always lists. A `/def listworlds` of your own replaces the macro ([[/wpmu_dialog]]).
<!-- gui -->
* `-g` and, in the WaypointMU Client, `/listworlds` typed alone come from cairn-gtf's `/listworlds` macro (`cairn-worlds.tf`); the built-in `/@listworlds` always lists. A `/def listworlds` of your own replaces the macro ([[/wpmu_dialog]]).
<!-- end -->

## Compatibility

TinyFugue-compatible.
<!-- tui -->
`-g` is WaypointMU's own (TinyFugue has no `-g`).
<!-- gui -->
`-g` is WaypointMU's own (TinyFugue has no `-g`).

In the WaypointMU Client `/listworlds` typed with no arguments opens the World manager; from scripts it lists, as in TinyFugue.
<!-- end -->

## See also

<!-- tui -->
[[The world form and manager]],
<!-- gui -->
[[The World manager]],
<!-- end -->
[[/addworld]], [[/listsockets]], [[/saveworld]], [[/wpmu_dialog]], [[Patterns]], [[World and connection functions]]
