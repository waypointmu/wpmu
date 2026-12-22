---
title: Lua scripting
topics: lua, lua scripting
section: Lua and JavaScript
order: 10
---
# Lua scripting

Next to the TinyFugue-compatible language, both clients run **Lua 5.1**. Use Lua for larger, structured scripts: tables, functions, string handling and modules. Keep using the scripting language for quick triggers and for TinyFugue scripts you already have; the two can call each other.

Lua is the same in wpmu and the WaypointMU Client: the same engine runs it, the same `wpmu` table is its API, and both clients look for your scripts in the same folder.

## Try it

`/lua` runs one line of Lua for the world in front:

```
/lua wpmu.echo("hello from Lua")
/lua wpmu.echo(string.rep("-", 20))
/lua x = 6 * 7
/lua wpmu.echo("x is " .. x)
```

The last two lines show that `/lua` keeps its own globals between commands: `x` is still there for the next `/lua`. See [[/lua]] for the command itself.

## A first script

Save this as `greet.lua` in your Lua folder:

```
wpmu.trigger{
  match = '* says, "hello"',
  fn = function(m)
    wpmu.send("say Hello, " .. m[1] .. "!")
  end,
}
```

Then load it into the world in front:

```
/loadlua greet.lua
```

When someone says hello, your character answers. The pattern is a glob: `*` matches any text and is captured, so `m[1]` is the speaker. [[The Lua API]] lists everything a script can call.

## Where scripts live

| client | folder |
|---|---|
| macOS, Linux | `~/.wpmu/lua` |
| Windows | `%APPDATA%\WaypointMU\lua` |

`WPMU_HOME` in the environment moves the whole data folder. Both clients share it, so a script written for one runs in the other. A name without a folder is looked up there; give a full path to load a script from anywhere else.

Nothing in the folder runs by itself. To load scripts every time, put the `/loadlua` lines in a [[CONNECT hook|Hooks]] or in a startup file (see [[Startup files]]):

```
/def -F -hCONNECT -wmymud = /loadlua mymud.lua
```

## One Lua state per world

Every world has its own Lua state, started the first time that world needs one (a `/lua` or `/loadlua` for it, or a package). Inside it, each loaded script runs in its **own environment**: the globals a script sets are private to it, and changing `string` or `table` in one script never affects another. Scripts share data on purpose through `wpmu.var` (see [[Storing data]]).

`/lua_reload` throws away the world's handlers, timers and script globals and runs its loaded scripts again: use it after editing a file. `wpmu.var` values survive the reload.

## Where Lua runs in the order of things

A line from the game goes through three stages, always in this order:

1. the scripting language's triggers (`/def -t`), exactly as in TinyFugue;
2. Lua's triggers and `line` handlers;
3. JavaScript's triggers.

Each stage sees the line as the one before left it. A gag from an earlier stage does not stop Lua: a gagged line still reaches Lua's triggers, so a gagged line can still start an auto-heal.

What you type goes the other way: the scripting language handles it first (a line starting with `/` is a command and never reaches Lua), then Lua's aliases, then JavaScript's, then the game. An alias that handles the line keeps it from being sent.

## Talking to the scripting language

From Lua, `wpmu.tf("/echo -aB Hi")` runs one line of the scripting language, as if typed in that world. From the scripting language, `/lua` runs Lua. A macro can wrap a Lua function:

```
/def heal = /lua heal_me()
```

## The sandbox and the limits

Lua scripts cannot read or write your files, run programs, or open network connections. `io`, `os.execute`, `dofile`, `loadfile`, `debug` and native modules are not there; `require("name")` loads `name.lua` from the script's own folder only. The details are in [[The Lua API]].

Every call into a script (a trigger, a handler, a timer tick, loading a file) runs under limits: a number of Lua instructions, a time limit and a memory ceiling. A call that goes over is stopped with an error and the client keeps running; your other handlers still work. The limits are settings: see [[Security and permissions]].

`/scripts off` stops every Lua and JavaScript state at once, and `/scripts off -w world` one world's; your TinyFugue macros keep running. See [[/scripts]].

## Mudlet scripts

In wpmu a world can run Mudlet's Lua library instead of the plain `wpmu` API, so scripts and packages written for Mudlet work there. See [[Mudlet compatibility]].

## The old name

Scripts written for the earlier squat clients used a table called `squat`. It is still there as another name for `wpmu`, but it is deprecated: change your scripts to `wpmu`, because `squat` will be removed in a later release.

## See also

[[The Lua API]], [[/lua]], [[JavaScript scripting]], [[Mudlet compatibility]], [[Storing data]], [[Security and permissions]].
