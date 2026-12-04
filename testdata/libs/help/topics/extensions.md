---
title: Extensions
topics: extensions, extension, built-in extensions
section: Lua and JavaScript
order: 80
---
# Extensions

An **extension** adds a feature to the client itself, for every world, rather than scripts for one game. Extensions are written in JavaScript on the same API your own scripts use, and they come as [[Libraries]]: downloaded on first run, not built into the program. A [[package|Packages]], by contrast, belongs to one world.

## The built-in extensions

| extension | what it does |
|---|---|
| `cmcp-0.2` | the CMCP 0.2 console client: draws a game's CMCP consoles (gauges, radar, buttons) above the text; see [[CMCP console protocol]] |
| `wpmu-ui` | the widget toolkit that CMCP screens and scripts draw with (`wpmu.ui` in JavaScript) |

Both are the same in wpmu and the WaypointMU Client. When an extension is missing, the feature is missing: without `cmcp-0.2` a game that draws consoles stays text only. `cmcp-0.2` is off until you turn it on: `/package install cmcp-0.2` installs it and turns it on for the world. `/fetch_libs` in the WaypointMU Client, or `wpmu --fetch-libs`, downloads what is missing (see [[/fetch_libs]]).

An installed extension was checked when it was downloaded: it is a signed release from the WaypointMU registry, and its checksum is recorded and checked again at every start.

## Switching extensions in wpmu

```
/extensions                   list them, for the world in front
/extensions off cmcp-0.2      off in this world
/extensions on cmcp-0.2 -g    on in every world
/extensions default cmcp-0.2  this world follows the global switch
/extensions reload cmcp-0.2   stop and start it again
```

An extension is on unless you switch it off. A world's own switch wins over the global one; `-g` (or running the command with no world) sets the global one. The list shows each extension's version, whether it is on and running in this world, where it was loaded from, whether it is signed, and the permissions it holds there.

The switches are kept in `~/.wpmu/extensions.json`, which both clients read. In the WaypointMU Client, Preferences, Extensions shows the same switches; whether a world draws CMCP consoles is set in Preferences, Game interfaces, and in the world editor (**CMCP version**).

In wpmu, `enable_builtin_cmcp2` chooses who draws a world's CMCP screens: the `cmcp-0.2` extension (the default) or screens built into wpmu. See [[CMCP settings]].

## What an extension may do

An extension is not limited to one world's sandbox the way a package is, but it still holds only the permissions it was given (see [[Security and permissions]]). `cmcp-0.2` gets the GMCP packages of the console protocol, and the right to fetch layout packs from the game's own address, for each world it runs in, while CMCP is on there.

Extensions run under the same time limits as scripts, with a larger memory limit (`script_memory_ext`, 128 MiB by default). `/scripts off` stops them along with every other script, and with it any CMCP screen.

## Developing an extension

```
/extensions dev cmcp-0.2 ~/src/cmcp-0.2
/extensions reload cmcp-0.2
/extensions dev cmcp-0.2 off
```

`dev` loads an extension from a folder of your own instead of the installed copy, so you can work on it: `reload` picks up your edits, and `dev <id> off` goes back to the installed copy. A development copy is unsigned and unchecked, and the list marks it so.

## See also

[[/extensions]], [[Libraries]], [[Packages]], [[CMCP console protocol]], [[JavaScript scripting]].
