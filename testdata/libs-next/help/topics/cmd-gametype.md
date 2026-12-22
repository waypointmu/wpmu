---
title: Game type
topics: /gametype, gametype(), gametype_info(), game type, game types, game_type
section: Commands
order: 100
---
# Game type

Both clients work out what kind of game a connection reached: PennMUSH, CobraMUSH, TinyMUX, Evennia, CircleMUD, a MOO and so on. The game type decides which tools apply: the MU* family (PennMUSH, CobraMUSH, TinyMUX, TinyMUSH, RhostMUSH, TinyMUSE and other MU*s) gets the object editor and the softcode tools. A world can name its type, which always wins over detection.

## Usage

```
/gametype [-wworld]
/gametype [-wworld] type
/gametype [-wworld] auto
```

## Options

| Option | Meaning |
|---|---|
| `-wworld` | the world to show or change (the current world when left out) |

## Examples

```
/gametype
% Typhon: game type cobramush (CobraMUSH, gmcp 0.90: ...)
/gametype pennmush
/gametype auto
/worldset Typhon game_type=cobramush
/echo $[gametype()] $[gametype_info("family")]
```

## Details

* With no type, `/gametype` shows the current world's game type, where it came from and how sure the client is (0 to 1).
* With a type, it sets the game type for this connection only. `auto` drops the choice, so detection decides again.
* To keep a type for a world, use `/worldset world game_type=type` in wpmu, or the Game type field in the WaypointMU Client's world editor. `auto` there, or no setting, means detect.
* The types are `pennmush`, `cobramush`, `tinymux`, `tinymush`, `rhostmush`, `tinymuse`, `mush` (another MU*), `circlemud`, `rom`, `smaug`, `diku` (another Diku), `lpmud`, `lambdamoo`, `evennia`, `muck`, `coldmud`, `coffeemud`, `ironrealms`, `custom` (another MUD), and `other` (something else: no tools).
* Detection looks at, from most to least sure:
  * the MSSP status report: `CODEBASE` names the server, `FAMILY` its family;
  * GMCP `Cobra.Server`, which names the server;
  * the answer to a version question. When nothing better is known a few seconds after you log in, the client sends `think` with `version()` once; the answer is hidden. A game that is not a MU* says it does not know the command, and that line is hidden too;
  * the welcome text: a server's name in the first 120 lines;
  * the world type of `/addworld -T` (such as `tiny.mush`), only a guess.
* A surer signal replaces a less sure one; a named server is never replaced by its family's catch-all type.
* `gametype(world)` returns the type, or an empty string while it is not known or the world is not connected.
* `gametype_info(field, world)` returns one field: `type`, `family`, `name`, `source` (`world`, `user`, `mssp`, `gmcp`, `probe`, `banner` or `hint`), `confidence`, `signal` or `detected` (what detection found, also while a choice is in force).
* Scripts read the same through `wpmu.session.game_type()` and `wpmu.session.set_game_type(type)` in Lua, and `wpmu.session.gameType()` and `wpmu.session.setGameType(type)` in JavaScript.
* `/gametype` returns 1 on success, 0 on failure.

## Compatibility

A wpmu and WaypointMU Client command; TinyFugue has no game types.

## See also

[[/worldset]], [[/addworld]], [[Protocol functions]], [[Worlds]]
