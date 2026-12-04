---
title: /lua
topics: /lua, /loadlua, /lua_reload
section: Commands
order: 100
---
# /lua

Run Lua code, load Lua scripts, and restart Lua, for the world you are playing in. Both clients have these commands.

## Usage

```
/lua code
/loadlua file
/lua_reload
```

## Examples

Try a line of Lua:

```
/lua wpmu.echo("hello from Lua")
hello from Lua
```

Values you set stay for the next `/lua` in the same world:

```
/lua count = 41
/lua count = count + 1; wpmu.echo(count)
42
```

Load a script from your Lua folder, and load it again after editing:

```
/loadlua greet.lua
/lua_reload
```

Call a Lua function from a trigger:

```
/def -t'* tells you: *' tell_lua = /lua on_tell("%1", "%-3")
```

## Details

* Each world has its own Lua state, created the first time you use Lua in it. Commands act on the current world: the one whose trigger or hook is running, else the world in front. Typed in the console with no world, they use a state of their own.
* `/lua code` runs `code` in the world's console environment, where globals you set are kept from one `/lua` to the next. Errors are shown in the output, and `/lua` returns 0.
* `/loadlua file` runs a script in an environment of its own. A relative name is looked for in the `lua` folder of your data folder (`~/.wpmu/lua`, shared by both clients); a full path works too. Loading the same file again first removes what its previous run set up (triggers, aliases, timers, handlers).
* `/lua_reload` closes the world's Lua state, starts a fresh one and runs again every file loaded into it with `/loadlua`. What you typed with `/lua` is not replayed.
* Lua runs after the TinyFugue-compatible triggers on each line, and its aliases see what is sent to the game. Calls are limited in time and memory: a script that runs too long is stopped and reported, and the client keeps running (see [[Security and permissions]]).
* A world in Mudlet mode (`lua_mode=mudlet`) runs Mudlet's Lua library instead, so scripts written for Mudlet work: see [[Mudlet compatibility]].
* When scripts are switched off with `/scripts off`, these commands say so and do nothing.
* Without a value, `/lua` and `/loadlua` print a usage line.

## Compatibility

Not TinyFugue commands: Lua is a WaypointMU addition. A TinyFugue build with its Lua plug-in also had a `/loadlua`, with a different API; its `/calllua` and `/purgelua` are not supported (see [[Commands that are not supported]]).

## See also

[[Lua scripting]], [[The Lua API]], [[/js and /loadjs]], [[/scripts]], [[Mudlet compatibility]], [[Packages]]
