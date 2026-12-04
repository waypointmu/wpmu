---
title: /dc
topics: /dc, disconnect, close
section: Commands
order: 100
---
# /dc

Closes a connection.

## Usage

```
/dc [world]
/dc -all
```

## Examples

```
/dc                close the world you are in
/dc Cave           close another world
/dc -all           close every connection
```

The world's window shows `% Connection to Cave closed.` (and so does the window in front, if that is another world).

## Details

* With no argument, `/dc` closes the current world: the one whose text is being handled, otherwise the one in front. With nothing connected it says `no current socket`; for a world that is not connected, `Not connected to Cave`.
* The connection becomes a dead socket: it stays in [[/listsockets]], marked `!`, and its window keeps its text so you can read what happened. Connecting again reuses the same window (in the WaypointMU Client, the same tab).
* `/dc` does not run the `DISCONNECT` hook; that hook is for connections the game (or the network) closes.
* Returns 1 on success, 0 on failure.
* In the WaypointMU Client, closing a tab also closes its connection.

## Compatibility

TinyFugue-compatible.

## See also

[[/connect]], [[/reconnect]], [[/listsockets]], [[/quit]], [[Hooks]]
