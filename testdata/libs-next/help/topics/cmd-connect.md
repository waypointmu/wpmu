---
title: /connect
topics: /connect, /rconnect, /lconnect, relays
section: Commands
order: 100
---
# /connect

Opens a connection to a world you have defined, or to any address.

## Usage

```
/connect [-lqxfb] [world]
/connect [-lqxfb] host port
/connect [-lqxfb] -r [relay] host port
/connect [-lqxfb] -r [relay] world
/connect [-lqxfb] -L host port
```

## Options

| Option | Meaning |
|---|---|
| `-l` | do not log in automatically this time |
| `-q` | quiet login: hide the first lines the game sends after the login |
| `-x` | use TLS for this connection |
| `-f` | bring the new connection to the front |
| `-b` | keep it in the background |
| `-r [relay]` | open the connection on a relay (see "Relays" below) |
| `-L` | open it on this computer, whatever new worlds open on by default |

Put TinyFugue's options before `-r`.

## Examples

```
/addworld -Ttiny Cave bob swordfish cave.example.org 4201
/connect Cave
```

```
% Trying to connect to Cave: 192.0.2.7 4201.
% Connected to Cave.
```

Other forms:

```
/connect -b Hub                   connect, stay where you are
/connect mud.example.org 4000     no saved world needed
/connect -x secure.example.org 4443
```

## Details

* The world must be defined (see [[/addworld]]) and must not already have a live connection (`socket to Cave already exists`). With no argument, the first world defined is used.
* `/connect host port` makes a temporary world named `(unnamed1)`, `(unnamed2)` and so on. It is forgotten when its connection ends; [[/reconnect]] can still bring it back.
* Connecting happens in the background: `/connect` returns 1 once the attempt has started and 0 if it could not start. Messages follow in the world's window: "Hostname lookup ... in progress", "Trying to connect to ...", then "Connected to ...". A name with several IPv4 addresses is tried address by address. If every attempt fails you get "Unable to connect" (or "Connection to ... failed") and the world stays in [[/listsockets]] as a dead socket.
* **Where it appears.** A connection started from the world in front, or from no world, comes to the front; one started from a background world's trigger or hook stays in the background. `-f` and `-b` override that.
* **After connecting** the `CONNECT` hook runs, and then, when `%login` is on and the world has a character and password, the `LOGIN` hook, which sends the login for the world's type. `-l` skips the login. `-q` hides up to 25 lines of the game's login text, stopping early at a line beginning "Use the WHO command" or the line "### end of messages ###".
* Failures run the `CONFAIL` hook, and `ICONFAIL` for each address that failed while others remain to try. See [[Hooks]].
* **TLS.** The server's certificate is checked (TinyFugue does not check it). A certificate that does not verify, such as a game's self-signed one, is refused with its SHA-256 fingerprint and the commands that accept it: `/worldset world tls=pin` pins it, `tls=insecure` turns checking off. See [[Connecting to a game]], "Certificates".
* In the WaypointMU Client each connection is a tab; in wpmu each world has its own output window.

<!-- tui -->
## Several connections to one world

In wpmu, `-a` opens another connection to a world that already has one: a second character, or a second look, on the same game.

```
/connect -a Cave
/connect -a mud.example.org 4000
```

* The world is still one record: the same address, scripts, packages and history. Each connection has its own window, its own pager and its own prompt, and its own state when the game turns echo off for a password.
* The first connection keeps the world's name. The next are named `Cave#2`, `Cave#3` and so on; [[/listsockets]] shows them as `Cave (2)`. Use the name with the `#` in [[/fg and /bg]] and [[/dc]]: `/fg Cave#2`, `/dc Cave#2`. A plain `Cave` always means the first.
* With no live connection to the world, `-a` is a plain connect. With `host port` it uses the world already saved for that address, if there is one.
* GMCP+ screens and widgets, the Lua and JavaScript scripts, MXP and the game's GMCP values follow the world, so a second connection shares them with the first.
* The relay holds each connection as its own session, so `/assume` and `/release` take the name too ([[/assume and /release]]).
<!-- end -->

## Relays

A relay is another WaypointMU engine this client is attached to: a `wpmu --headless` on a server, or any wpmu with its remote relay on (`/relay on`), paired in the WaypointMU Client's World manager (where it is a group showing its worlds) or attached with `/attach` in wpmu. A world opened on a relay keeps running there when this computer sleeps or quits, and shows here as a tab (in wpmu, a `world@relay` world).

```
/connect -r Nexus mud.example.org 4000   on the relay named Nexus
/connect -r mud.example.org 4000         on the relay you used last
/connect -r Nexus Cave                   Cave, on Nexus
/connect -L mud.example.org 4000         on this computer
```

* **Which relay.** After `-r`, the next word is the relay when it is the name of a paired relay. Otherwise you named none, and `/connect` uses the relay you connected through last, else your default relay, else the only paired relay; with several paired and none of those, or none paired, it tells you and connects nothing.
* **A relay and a host of the same name.** The relay wins. To mean the host, write `-r -- name port` or quote it: `-r "name" port`.
* **A world.** A world you defined here is opened there at its address (its name and TLS go with it); a name you have not defined here is the relay's own world of that name.
* **The default.** A plain `/connect` (no `-r`, no `-L`) opens on this computer unless you chose a relay: "Open new worlds on" in the relay's group in the WaypointMU Client's World manager, `/set connect_via=` and the relay's name in wpmu (the host you attached to; empty is this computer). `-L` always opens here.
* **Typed in a relay's world.** `/connect` is about this computer, so it runs here even when typed in a tab of a world held by a relay; so do the other client commands (`/quit`, `/help`, `/devtools` and the like). Game text and world commands such as `/def` or `/send` typed there go to the relay, where that world's scripts run.
* `/rconnect` is `/connect -r` and `/lconnect` is `/connect -L` (both from the cairn-gtf library).
* A relay world that ended has a Reconnect button in the WaypointMU Client; a relay too old to reconnect a world from here says so in the world's strip.

## Compatibility

TinyFugue-compatible. Connections through `%proxy_host` and connectionless worlds are not supported. `-r` and `-L` are WaypointMU's; without them `/connect` is TinyFugue's.

## See also

<!-- tui -->
[[squatter]],
<!-- end -->
[[/addworld]], [[/world]], [[/reconnect]], [[/dc]], [[/fg and /bg]], [[/listsockets]], [[/reply and /retry]], [[Connecting to a game]]
