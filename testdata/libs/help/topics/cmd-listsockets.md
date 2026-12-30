---
title: /listsockets
topics: /listsockets
section: Commands
order: 100
---
# /listsockets

Lists your connections: which one is in front, their state, and how much text is waiting in each.

## Usage

```
/listsockets [-sn] [-mstyle] [-Sfield] [-Ttype] [name]
```

## Options

| Option | Meaning |
|---|---|
| `-s` | world names only, one per line (for scripts) |
| `-n` | show numeric addresses instead of host names |
| `-Sfield` | sort by `name`, `type`, `host`, `port`, `character`, `lines` (unseen lines) or `idle`; `-S-` keeps the list order |
| `-Ttype` | only worlds whose type matches the pattern |
| `-mstyle` | the matching style for `name` and `-T` (default `%matching`) |

## Examples

```
/listsockets
```

```
       LINES IDLE TYPE        NAME            HOST              PORT
*C        fg   2s tiny        Cave            cave.example.org  4201
 X        12   5m tiny        Hub             hub.example.org   4000
 !         0   1h telnet      Library         (null)            (null)
```

(The real HOST column is wider.) In a script, `-s` gives the names:

```
/echo connected: $(/listsockets -s)
```

## Details

* The first column has `*` on the current world.
* The second column is the state: `?` still connecting, `C` connected, `X` connected with TLS, `S` in the middle of telnet negotiation, `!` dead (the connection has ended). A lower-case letter means the game compresses the stream (MCCP).
* LINES is `fg` for the world in front; for the others, the number of lines you have not seen yet.
* IDLE is how long ago the world last sent something.
* A dead socket's host and port show as `(null)`. In wpmu it stays listed until you have looked at it and moved to another world; in the WaypointMU Client, until you close its tab.
<!-- tui -->
* In wpmu, a world with more than one connection ([[/connect]] with `-a`) is listed once for each, the later ones as `name (2)`, `name (3)`. The commands that take a world, such as `/fg` and `/dc`, accept `name#2` for the second.
<!-- end -->
* With no connections it prints `Not connected to any sockets.` (nothing with `-s`). Returns the number of connections listed.
* In the WaypointMU Client each connection is a tab, and the tabs show the same information.

## Compatibility

TinyFugue-compatible.

## See also

[[/listworlds]], [[/fg and /bg]], [[/connect]], [[/dc]], [[World and connection functions]]
