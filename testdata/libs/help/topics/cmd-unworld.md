---
title: /unworld and /purgeworld
topics: /unworld, /purgeworld
section: Commands
order: 100
---
# /unworld and /purgeworld

Forget world definitions: `/unworld` by name, `/purgeworld` by pattern.

## Usage

```
/unworld name...
/purgeworld [-mstyle] pattern
```

## Examples

```
/addworld Scratch
/addworld Tmp1
/addworld Tmp2
/unworld Scratch
/purgeworld Tmp*
/unworld Nope
```

The last line prints `% UNWORLD: No world Nope`.

## Details

* `/unworld` takes any number of names and returns how many worlds it removed. An unknown name is reported and skipped.
* A world that is in use (connected, or the world a running command belongs to) is not removed: `Cave is in use.` Disconnect it first with [[/dc]].
* Removing a world also removes its output history and closes its log, removes the macros that belong to that world, and stops its timers and processes ([[Timers and processes]]).
* `/unworld DEFAULT` removes the `DEFAULT` world.
* `/purgeworld` is a library macro: it runs `/unworld` on every name that `/listworlds -s` lists for the pattern, so it takes the same `-m` matching style ([[Patterns]]).
* Only the definitions in memory change. Run [[/saveworld]] afterwards if you want the world file to forget them too. In the WaypointMU Client, deleting a world in the world manager removes it from the saved list.

## Compatibility

TinyFugue-compatible.

## See also

[[/addworld]], [[/listworlds]], [[/saveworld]], [[/renameworld]], [[Worlds]]
