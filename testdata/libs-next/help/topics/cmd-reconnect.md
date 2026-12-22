---
title: /reconnect
topics: /reconnect, reconnect
section: Commands
order: 100
---
# /reconnect

Connects a world again, at exactly the address it last connected to, after its connection has ended.

## Usage

```
/reconnect [world]
```

## Examples

```
/reconnect              the world you are in
/reconnect Cave         another world
```

After a quick connection such as `/connect mud.example.org 4000` has ended, `/reconnect` in its window brings it back, even though the temporary world was forgotten when the connection closed.

## Details

* With no world, `/reconnect` uses the world whose text or event is being handled, else the world in front, else the world that connected most recently. If no world has connected yet it says so and suggests `/connect`.
* It uses the address (host, port and TLS) of the last connection. For a saved world the rest (type, character, password) comes from the world's definition as it is now; a temporary `(unnamedN)` world is defined again first. A world that is defined but has never connected uses its definition.
* The connection goes through the usual path: same window (or tab), the `CONNECT` hook, and the automatic login if the last connection had one. It always comes to the front.
* A world whose connection is still open, or still opening, is left alone: "Cave is still connected; /dc first".
* Returns 1 when the connection attempt starts, 0 otherwise.
* In the WaypointMU Client, the **Reconnect** button on a disconnected tab does the same thing.

## Compatibility

A WaypointMU command: TinyFugue has no `/reconnect`. For repeated automatic retries use [[/reply and /retry|/retry]].

## See also

[[/connect]], [[/dc]], [[/world]], [[Connecting to a game]]
