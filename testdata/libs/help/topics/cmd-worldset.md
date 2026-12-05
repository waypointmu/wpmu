---
title: /worldset
topics: /worldset
section: Commands
order: 100
---
# /worldset

Keeps per-world settings that a world definition has no room for, such as script limits or the Lua mode, in wpmu.

## Usage

```
/worldset
/worldset world
/worldset world name=value [name=value...]
/worldset -r world name [name...]
```

## Options

| Option | Meaning |
|---|---|
| `-r` | remove the named settings from the world |

## Examples

```
/worldset Nexus script_memory=128M
/worldset Nexus lua_mode=mudlet
/worldset Nexus tls=pin
/worldset Nexus game_type=cobramush
/worldset Nexus notes="red alert"
/worldset Nexus
/worldset -r Nexus notes
/worldset
```

## Details

* With no arguments it lists every world that has settings; with a world, that world's settings (`No settings for Nexus.` when it has none).
* A value with blanks goes in double quotes. Setting names are letters, digits and underscores.
* The settings wpmu uses:

| Setting | Meaning |
|---|---|
| `script_soft_deadline`, `script_deadline`, `script_alias_deadline`, `script_load_deadline`, `script_memory`, `script_memory_ext`, `lua_max_instructions`, `script_send_rate`, `script_breach_max`, `script_breach_window`, `script_max_waits`, `script_max_waits_package`, `script_max_wait_time` | this world's script limits, in place of the values set with `/set` ([[Security and permissions]]) |
| `lua_mode` | `native` (the default) or `mudlet`: run this world's Lua as Mudlet scripts ([[Mudlet compatibility]]) |
| `enable_builtin_cmcp2` | `true` or `false`: which CMCP screens this world uses ([[CMCP settings]]) |
| `group` | the group the world is listed under in a World manager (wpmu's world form and the WaypointMU Client's, where a relay's worlds show in their groups) |
| `game_type` | the kind of game the world is, in place of detection: `cobramush`, `pennmush`, `evennia`... or `auto` ([[Game type]]). An unknown type is refused. |
| `mudlet_push` | what a Mudlet interface the game offers does: `never`, `ask` or `automatic` ([[Mudlet compatibility]]) |
| `ui_place` | what a game's new panel does: `allow`, `ask` or `deny` |
| `emoji`, `emojitype` | `on` or `off`: emoji shortcodes, and typed faces turned into emoji ([[Emoji]]) |
| `tls` | the TLS certificate check: `verify` (the default), `pin` (trust on first use) or `insecure` ([[Connecting to a game]], "Certificates"). `pin` after a refused certificate pins the certificate you were shown; `verify`, `insecure` or `-r` forget the pin. |

* Other names are stored as you give them, for features that read them. A script limit with a bad value is refused.
* The settings are saved at once to `worldsets.tf` in the data folder and loaded after your startup file; `wpmu -f` skips them. The world file itself stays in the plain TinyFugue format.
* Returns 1 on success (for a listing, the number of worlds listed), 0 on failure.
* The WaypointMU Client does not have `/worldset`: its world editor holds these choices (game type, layout, local echo, CMCP, encoding, certificate, script limits, Lua mode, MXP and Pueblo).
* [[/addworld]] in wpmu takes the same settings after the world's address, as `name=value` words.

## Compatibility

A wpmu command; TinyFugue has no `/worldset`.

## See also

[[/addworld]], [[Game type]], [[Worlds]], [[Startup files]], [[Security and permissions]]
