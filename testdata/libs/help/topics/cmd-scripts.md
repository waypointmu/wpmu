---
title: /scripts
topics: /scripts
section: Commands
order: 100
---
# /scripts

The off switch for Lua and JavaScript: stop every script at once, everywhere or in one world, when something misbehaves. Both clients have it.

## Usage

```
/scripts [on|off] [-w world]
```

## Options

| Option | Meaning |
|---|---|
| `-w world` | Only this world (also written `-wworld`). Without it, every world. |

## Examples

```
/scripts off
% Scripts off: every Lua state and JS runtime stopped.
/scripts
% Scripts are off.
/scripts on
% Scripts on.
```

Just one world:

```
/scripts off -w mymud
% Scripts off for mymud.
/scripts
% Scripts are on.
% Scripts are off for mymud.
```

## Details

* `/scripts off` stops at once every Lua state and JavaScript runtime (or the one world's): their triggers, aliases, timers and windows go away, and so do the packages and extensions that run in them, such as a CMCP screen. Your TinyFugue-compatible macros, triggers and hooks are not touched.
* While scripts are off, `/lua`, `/loadlua`, `/lua_reload`, `/js` and `/loadjs` print a note saying so and do nothing.
* `/scripts on` allows scripts again. It does not restart what was stopped: the next `/lua` or `/js` starts a fresh state, and you load your scripts again (in wpmu, reconnecting a world also starts its packages again).
* `/scripts on` without `-w` also clears every world's own switch.
* `/scripts` alone shows the state: on or off for all worlds, then each world switched off on its own.
* The switch lasts until you change it or the program ends; it is not saved.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/lua]], [[/js and /loadjs]], [[Security and permissions]], [[/extensions]], [[/restrict]]
