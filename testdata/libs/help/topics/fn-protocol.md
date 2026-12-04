---
title: Protocol functions
topics: protocol functions, gmcp(), msdp(), atcp(), option102(), gmcp_get(), gmcp_json(), gmcp_has(), gmcp_send(), msdp_get(), msdp_send(), mssp_get(), gmcp-functions
section: Functions
order: 100
---
# Protocol functions

Many games send structured data alongside the text you read: your health, the room you are in, its exits. The usual ways of sending
it are GMCP (messages with JSON data), MSDP (named variables) and MSSP (a status report about the server). These functions send
such messages to the game and read the data it has sent. [[Telnet and game protocols]] explains the protocols and the settings that
turn them on.

The two clients differ here:

| function | wpmu | the WaypointMU Client |
|---|---|---|
| `gmcp()`, `msdp()` | sends | not supported |
| `gmcp_send()`, `msdp_send()` | sends | no such function |
| `gmcp_get()`, `gmcp_json()`, `gmcp_has()` | reads | no such function |
| `msdp_get()`, `mssp_get()` | reads | no such function |
| `atcp()`, `option102()` | not supported | not supported |

A function that is not supported prints "not supported by this client" and returns 0; calling one that does not exist is an
error ("no such function") that stops the command. In the WaypointMU Client, scripts can read
game data through the `GMCP` and `MSDP` hooks (below), or from Lua or JavaScript: see [[Lua scripting]] and [[JavaScript scripting]].

Every function on this page needs a connected world that has agreed to use the protocol; otherwise a sending function returns 0
and a reading function returns an empty value.

## Reading what the game sent

wpmu keeps the latest data of each kind for every connection. The readers name a piece of it by a path of dotted names: the GMCP
package, then the keys inside its data. A list is indexed by number, counting from 0. Each reader takes the world as an optional
last argument; without it, the world in front is used.

### gmcp_get()

`gmcp_get(path, world)` returns one GMCP value as text. A number comes back as digits, true as 1 and false as 0, a list as its
items separated by `, `, and an object as `key=value` pairs separated by spaces. A path with no data gives an empty string.

```
/echo HP $[gmcp_get("Char.Vitals.hp")]/$[gmcp_get("Char.Vitals.maxhp")]
/echo first exit: $[gmcp_get("Room.Info.exits.0")]
```

### gmcp_json()

`gmcp_json(path, world)` returns a value or a whole package as JSON text. `gmcp_json("")` returns everything received from the
world, which is the quickest way to see what a game sends.

```
/echo $[gmcp_json("Char.Vitals")]
```

### gmcp_has()

`gmcp_has(path, world)` returns 1 if anything has arrived for `path`, and 0 if not. Use it to tell "not sent yet" from "empty".

```
/if (gmcp_has("Char.Vitals")) \
    /echo vitals: $[gmcp_get("Char.Vitals")]%; \
/endif
```

### msdp_get()

`msdp_get(name, world)` returns an MSDP variable as text. A list comes back as `{ a b c }` and a table as `[ key=value ... ]`.

```
/echo health $[msdp_get("HEALTH")]
```

### mssp_get()

`mssp_get(name, world)` returns one entry of the server's MSSP status report, such as `NAME`, `PLAYERS` or `UPTIME`.

```
/echo $[mssp_get("NAME")] has $[mssp_get("PLAYERS")] players
```

## Sending to the game

### gmcp()

`gmcp(message, world)` sends a GMCP message written as one string: the package name, a space, then its JSON data, if any. The
world is optional. It returns 1 when the message was sent. This is the TinyFugue form; `gmcp_send()` below takes the parts
separately.

```
/test gmcp('Core.Supports.Set ["Char 1", "Room 1"]')
```

### gmcp_send()

`gmcp_send(package, json, world)` sends a GMCP message with the package name and the JSON data as separate arguments. The data and
the world are optional. It returns 1 when the message was sent.

```
/test gmcp_send("Char.Skills.Get", '{"group": "combat"}')
```

### msdp()

`msdp(text, world)` sends an MSDP command written as `NAME=value`, or `NAME={ a b c }` for a list. The world is optional. It
returns 1 when the command was sent.

```
/test msdp("REPORT={ HEALTH MANA ROOM_NAME }")
```

### msdp_send()

`msdp_send(name, value, ...)` sends an MSDP command to the world in front. With one value it is sent as a single value; with more,
they are sent as a list. It returns 1 when the command was sent.

```
/test msdp_send("REPORT", "HEALTH", "MANA")
```

### atcp() and option102()

`atcp(message, world)` (ATCP, the older protocol GMCP grew from) and `option102(message, world)` (telnet option 102, used by a few
games) are not supported by either client. They print a message and return 0.

## Reacting as data arrives

Both clients run the `GMCP` hook whenever a GMCP message arrives, with the package name and its JSON data as arguments, and the
`MSDP` hook for each MSDP variable, with `NAME=value` as the argument. So even in the WaypointMU Client, where the readers above
are not available, a hook can react to game data by matching its text. In wpmu a hook can also read the data with `gmcp_get()`:

```
/def -hGMCP -t'Char.Vitals *' lowhp = \
    /if (gmcp_get("Char.Vitals.hp") < 20) \
        /echo -aBCred LOW HP%; \
    /endif
```

See [[Hooks]] for hooks in general.

## Compatibility

`gmcp()` and `msdp()` send, as TinyFugue's do, in wpmu. The `gmcp_`, `msdp_` and `mssp_` names are additions in wpmu. `atcp()` and
`option102()` are not supported.

## See also

[[Functions]], [[Telnet and game protocols]], [[Hooks]], [[World and connection functions]]
