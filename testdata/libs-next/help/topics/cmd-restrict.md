---
title: /restrict
topics: /restrict
section: Commands
order: 100
---
# /restrict

Lock away parts of the program so that scripts, and anyone typing at your keyboard, cannot reach beyond the game: no shell, no files, no new connections. A level can be raised but never lowered until the program restarts.

## Usage

```
/restrict [none|shell|file|world]
```

## Levels

| Level | What stops working |
|---|---|
| `none` | Nothing (the starting level). |
| `shell` | Running programs: `/sh`, `/sys`, `/quote !`, `/signal`, and opening a pipe with `tfopen()`. |
| `file` | Everything `shell` stops, plus reading and writing files and changing folder: `/load`, `/save` and the other save commands, `/log`, `/quote '`, `tfopen()` on files, `/lcd`. |
| `world` | Everything `file` stops, plus defining or reaching new worlds: `/addworld`, and `/connect` to a host and port that is not a defined world. |

Each level includes the ones above it.

## Examples

```
/restrict
% restriction level: none
/restrict shell
/sh ls
% SH: restricted
/restrict none
% RESTRICT: restriction level cannot be lowered
```

Lock down a shared account at the end of your startup file:

```
/restrict file
```

## Details

* With no level, `/restrict` prints the current level and returns its number (0 for `none` up to 3 for `world`).
* With a level, it raises the restriction and returns the new level's number. Asking for a lower level than the current one is an error and returns 0. Level names are not case sensitive, and a level may also be given by its number (`/restrict 2` is `/restrict file`).
* A command that is refused prints `restricted` and returns 0; nothing else happens.
* Code that runs on someone else's behalf can be given a level of its own by the client: in wpmu, the commands and scripts of a paired remote device. When such code runs `/restrict`, it raises only its own level, never yours, and it can never lower it. Everything that code defines (macros, triggers, hooks, `/repeat` processes) keeps that level whenever it runs later.
* Lua and JavaScript have their own permissions; `/restrict` covers the scripting language's commands. See [[Security and permissions]].

## Compatibility

TinyFugue-compatible for the four levels by name. TinyFugue also accepts the numbers 0 to 3; WaypointMU accepts only the names. The per-script levels are a WaypointMU addition.

## See also

[[Security and permissions]], [[/sh and /sys]], [[/quote]], [[/lcd, /cd and /pwd]]
