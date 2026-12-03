---
title: What wpmu adds to scripting
topics: gtf-functions, gmcp-functions, scripting-additions, wpmu-functions, /js, /loadjs, javascript
section: Scripting
order: 20
---
# What wpmu adds to scripting

These commands, functions and hooks exist in wpmu and not in TinyFugue. All are ordinary parts of the language: you use them in macros, triggers, expressions and your startup file.

## Lua

wpmu runs Lua 5.1 next to TF, one Lua state per world. TF always runs first: a game line goes through TF's triggers exactly as in TinyFugue, then through Lua's (`wpmu.trigger`, `wpmu.on("line", ...)`), which see TF's gag as `line.gagged`. What TF sends to a world passes Lua's aliases (`wpmu.alias`) last, so an alias can consume or rewrite it; a `/command` never reaches them.

| command | does |
|---|---|
| `/lua <code>` | run Lua in the current world's state |
| `/loadlua <file>` | load a script into the current world (a relative name is looked up in `~/.wpmu/lua`) |
| `/lua_reload` | restart the current world's Lua state and load its scripts again |
| `/scripts [on\|off] [-w world]` | the kill switch: `off` stops every Lua and JavaScript state (or one world's) at once; TF macros are untouched |

### Mudlet scripts in one world

`/worldset <world> lua_mode=mudlet` makes that world's Lua run Mudlet's own Lua library, so `/lua` and `/loadlua` scripts written for Mudlet work there: `cecho`, `decho`, `hecho`, `echo`, `send`, `sendAll`, `expandAlias`, `tempTrigger`, `tempRegexTrigger`, `tempAlias`, `tempTimer`, `killTrigger`, `enableTrigger`, `selectString`, `replace`, `setFgColor`, `deleteLine`, `matches`, `line`, `raiseEvent`, `registerAnonymousEventHandler`, the `gmcp` table, `sendGMCP`, `getMudletHomeDir` and the rest of phase 1. Mudlet triggers see each game line after TF's, can recolour or replace it, and what they `cecho` appears after it. `lua_mode=native` (the default) is wpmu's own Lua; other worlds and TF are unaffected. Changing the setting stops the world's Lua state; the next `/lua` starts it in the new mode.

| setting | does |
|---|---|
| `/reconnect [world]` | connect the current (or named) world again at the address it last connected to, also an unnamed world; the LOGIN and CONNECT hooks run as for `/connect`; a connected world is left alone |
| `/worldset <world> lua_mode=mudlet` | Mudlet compatibility for that world (`native` turns it off) |
| `/set mudlet_lua_dir=<dir>` | where Mudlet's Lua library (`mudlet-lua`) is, when it is not installed next to wpmu |
| `/package`, `/mudletrepo`, `/extensions` | Mudlet packages, Mudlet's repository and client extensions per world: see `/help packages` |

Mudlet's library is not part of the program: it is the `mudlet-lua` library, Mudlet's files unmodified. Without it wpmu says so once and the world's Lua stays native. A Mudlet script's files (`getMudletHomeDir()` is `/profile`) are kept in `~/.wpmu/mudlet/<world>`; it cannot reach other files. Mudlet's windows work too: miniconsoles, labels, gauges, user windows and Geyser (`Geyser.Label`, `Gauge`, `MiniConsole`, `HBox`, `VBox`, `Container`, `UserWindow`, `Adjustable.Container`). wpmu draws them over the output at their positions (8 x 16 pixels to a cell), with their stylesheet's colours, borders and alignment; fonts, sizes and images are the terminal's (an image shows as its file name). `setBorderTop` and the other borders move the game text inside them, and a click on a label with a click callback runs it. The mapper, sounds and HTTP are not supported yet: calling one raises an error naming it, which `pcall` can catch.

## JavaScript

wpmu also runs JavaScript (QuickJS), one set of scripts per world, started the first time a world needs it. JavaScript triggers run after Lua's on the same line and see it as Lua left it (a Lua rewrite, a gag); JavaScript aliases run after Lua's at the send boundary. Scripts use the same `wpmu.*` API as the built-in extensions: `wpmu.triggers.add({pattern, fn})`, `wpmu.line.text()`, `wpmu.send(text)`, and `wpmu.tf.eval(line)` to run a line of gtf (only your own scripts may).

| command | does |
|---|---|
| `/js <code>` | run JavaScript in the current world |
| `/loadjs <file>` | load a script into the current world (a relative name is looked up in `~/.wpmu/js`) |

Lua and JavaScript calls are limited by the script limits below (`script_deadline` and the rest); a runaway handler is stopped and reported, and TF keeps running.

## Data the game sends (GMCP, MSDP, MSSP)

Games that speak these protocols send structured data (health, room, exits and so on). wpmu keeps the latest of it for every connection and lets scripts read it:

| function | returns |
|---|---|
| `gmcp_get("Char.Vitals.hp")` | one GMCP value as text; arrays count from 0 (`Room.Info.exits.0`) |
| `gmcp_json("Char.Vitals")` | a package as JSON text; `gmcp_json("")` is everything received |
| `gmcp_has("Char.Vitals")` | whether anything has arrived for that path |
| `msdp_get("HEALTH")` | an MSDP variable |
| `mssp_get("NAME")` | a value from the server's status report |
| `gmcp_send("Char.Vitals.Get")` | send a GMCP message; an optional second argument is the JSON body |
| `msdp_send("REPORT", "HEALTH", "MANA")` | send an MSDP command with its arguments |

Each reader takes an optional last argument naming a world (`gmcp_get("Room.Info.name", "mymud")`); without it, the world in front is used.

`gmcp("Package json")` and `msdp("VAR=value")` keep TinyFugue's meaning: they **send**. That is why the readers have the longer names.

Two hooks announce the data as it arrives:

| hook | arguments |
|---|---|
| `GMCP` | `Package {json}` |
| `MSDP` | `VAR=value` (arrays as `{ a b }`, tables as `[ k=v ]`) |

```
/def -hGMCP -t'Char.Vitals *' lowhp = \
    /if (gmcp_get("Char.Vitals.hp") < 20) \
        /echo -aBCred LOW HP%; \
    /endif
```

Panels read the same data directly, with no script at all: see [[Panels and layouts]].

## Screen

| | |
|---|---|
| `term_width()`, `term_height()` | the size of the terminal, for scripts that draw to fit it |
| `worldfile()` | the path of the world file the `WORLDFILE` macro names (`~` expanded), or an empty string |
| macro `gtf_startup` | what wpmu does after your startup file (it loads the world file); `/undef` or redefine it in your startup file: [[Worlds and world files]] |
| hook `RESIZE` | the terminal changed size; the arguments are the new width and height |
| `/panel`, `/layout` | panels around the output window — [[Panels and layouts]] |
| `/canvas`, `/sprite` | drawing surfaces and vector pictures — [[Canvases and sprites]] |
| `/sidebar`, `/panelhp` | helpers written in the language: [[Panels and layouts]] |

## Running the program

| | |
|---|---|
| `/restart` | replace wpmu without dropping connections — [[Restarting without dropping connections]] |
| `/update` | check for and install a new version — [[Updating wpmu]] |
| `/version` | wpmu's version; `/ver` and the variable `TFVERSION` give the TinyFugue release wpmu is compatible with, which is what scripts compare against |
| `/cmcp` | the console protocol — [[CMCP keys and commands]] |
| `/squatter`, `/pair` | remote access — [[Squatter]]; its hooks and variables are in [[Squatter hooks]] and [[Squatter settings]] |

## Differences in familiar things

* `%version` holds wpmu's own version text. Scripts that need to know which TinyFugue language level is available should test `TFVERSION` (or call `/ver`).
* The terminal type wpmu announces to a game is `TINYFUGUE` first and `GTF` afterwards (see [[Network protocols]]), because games recognise TinyFugue by name.

See also: [[Scripting in wpmu]], [[Commands and variables index]].
