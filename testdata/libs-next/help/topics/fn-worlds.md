---
title: World and connection functions
topics: world functions, addworld(), fg_world(), is_connected(), is_open(), nactive(), nread(), world_info(), fake_recv(), worldfile()
section: Functions
order: 80
---
# World and connection functions

A world is a saved definition of a game you can connect to: its name, address, character and so on (see [[Worlds]]). A connection
to a world is called a socket. These functions define worlds, read their settings, and tell a script whether a world is open,
which world is in front, and how much unseen text is waiting.

Many of them take an optional world name. Without one they use the current world: the world of the trigger or hook that is running,
or else the world in front. Inside a trigger for a background world, that is the background world, not the one you are looking at.

The examples below were run with no connection open, so they show the answers for worlds that are defined but not connected.

## addworld()

`addworld(name, type, host, port, character, password, file, flags, srchost)` defines a world, or replaces the definition of one
that exists, and returns 1 on success or 0 on failure. Only `name` and `type` are required; the rest may be left out from the end.

* `name` may not contain spaces.
* `type` is a label such as `tiny` or `lp`, used by triggers and hooks that are limited to a type of world. It may be empty.
* `host` and `port` may both be empty for a world with no connection.
* `file` is a script file loaded when you connect.
* `flags` is a string of letters: `x` to connect with TLS (an encrypted connection), `p` to ignore the proxy settings, `e` to show
  what you send as if the world had sent it.
* `srchost` is the local address to connect from.

A world called `default` supplies the character, password, type and file for worlds that leave them out. Redefining a world prints a
notice. The [[/addworld]] command is the usual way to define a world by hand.

```
/echo $[addworld("Cave", "tiny", "cave.example.org", 4201, "bob")]
/echo $[world_info("Cave", "host")]:$[world_info("Cave", "port")]
/echo $[addworld("bad name", "")]
```

Output:

```
1
cave.example.org:4201
% addworld: illegal world name: bad name
0
```

## world_info()

`world_info(world, field)` returns one setting of a world as text. `world_info(field)` asks about the current world, and
`world_info()` returns the current world's name. The fields are:

| field | gives |
|---|---|
| `name` | the world's name |
| `type` | its type |
| `character`, `password` | the login details |
| `host`, `port` | the address |
| `mfile` | the file loaded on connecting |
| `login` | 1 if automatic login is on for its connection |
| `proxy` | 1 if it is connected through a proxy |
| `src` | the local address of its connection |
| `cipher` | the TLS cipher of its connection, or empty |

An unknown world gives an empty string. An unknown field prints an error and gives an empty string.

```
/addworld -Ttiny Cave cave.example.org 4201
/echo $[world_info("Cave", "type")] $[world_info("Cave", "port")]
/echo [$[world_info("NoSuchWorld", "host")]] [$[world_info()]]
```

Output:

```
tiny 4201
[] []
```

## fg_world()

`fg_world()` returns the name of the world in front, the one whose text you are looking at, or an empty string when none is.

```
/echo foreground: [$[fg_world()]]
```

Output:

```
foreground: []
```

## is_connected() and is_open()

`is_connected(world)` returns 1 when the world has a working network connection, and 0 otherwise, including while a connection is
still being made. `is_open(world)` is broader: it returns 1 for any open socket, including one still connecting and one for a world
with no address. Without a name, both ask about the current world.

```
/addworld Scratch
/echo $[is_open("Scratch")] $[is_connected("Scratch")]
/def -i ping = /if (is_connected()) /send ping%; \
    /else /echo not connected%; /endif
/ping
```

Output:

```
0 0
not connected
```

## nactive()

`nactive()` returns how many worlds have text you have not seen yet. `nactive(world)` returns how many unseen lines that world has.
A world with no socket gives 0. Inside a trigger, the line that fired it is not counted yet.

```
/echo waiting: $[nactive()] worlds, $[nactive("Cave")] lines
```

Output:

```
waiting: 0 worlds, 0 lines
```

## nread()

`nread()` returns how many keyboard reads are waiting for you to type a line. Neither WaypointMU client waits for the keyboard in
the middle of a script, so it is always 0; it is kept so that TinyFugue scripts and the `@read` status field still work.

## fake_recv()

`fake_recv(text)` treats `text` as a line the world in front has just sent: triggers and hooks run, and the line is shown and logged
as game text. `fake_recv(text, world)` does the same for a named world, and `fake_recv(text, world, "r")` feeds `text` as raw
incoming data, so telnet codes are read and an unfinished last line becomes the prompt. It returns 1, or 0 when the world is not
open. It is the easiest way to test a trigger against real output.

```
/addworld Cave cave.example.org 4201
/echo $[fake_recv("Alice tells you: hi", "Cave")]
```

Output:

```
% fake_recv: no open world Cave
0
```

With Cave connected the same call returns 1 and the line goes through your triggers. To test triggers with no world open, use
[[/trigger]].

## worldfile()

`worldfile()` returns the path of your world definitions file, the file the `WORLDFILE` macro names, with `~` expanded, or an empty
string if there is none. A startup script can use it to decide whether to load or create that file. This function is wpmu's; the
WaypointMU Client does not have it. See [[Worlds]] and [[Startup files]].

```
/echo world file: $[worldfile()]
```

## Compatibility

TinyFugue-compatible, except that `nread()` is always 0. `worldfile()` is an addition in wpmu.

## See also

[[Functions]], [[Worlds]], [[/addworld]], [[/world]], [[/connect]], [[/fg and /bg]], [[Time functions]] (`idle()`, `sidle()`),
[[Protocol functions]]
