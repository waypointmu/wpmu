---
title: /localecho
topics: /localecho
section: Commands
order: 100
---
# /localecho

Asks the game whether it or the client should echo what you type. Games turn echo off for passwords; this command lets a script ask for it.

## Usage

```
/localecho [on|off]
```

## Examples

```
/localecho off          ask the game to echo (hides your typing)
/localecho on           ask the client to echo again
/localecho              1 if the client echoes, 0 if the game does
```

## Details

* `/localecho off` sends the game a telnet DO ECHO request; `/localecho on` sends DONT ECHO. The state changes when the game answers, not when you ask: a game that ignores the request leaves it as it was.
* While the game does the echoing, the client does not show what you type, as for a password prompt.
* `/localecho` with no argument returns 1 if the client is echoing for the current world, 0 if the game is. It prints nothing.
* It works on the current world; without a connection nothing is sent.
* Do not confuse it with `%kecho`, which decides whether the client copies your commands into the output window ([[Setting shortcuts]]).
* The library uses `/localecho` for `telnet` worlds and proxies ([[/telnet]]).
* In the WaypointMU Client a world's editor also has a **Local echo** choice, for whether your typing is shown in the output.

## Compatibility

TinyFugue-compatible.

## See also

[[Telnet and game protocols]], [[/telnet]], [[Setting shortcuts]], [[Special variables]]
