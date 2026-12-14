---
title: Extensions
topics: extensions, extension, built-in extensions
section: Lua and JavaScript
order: 80
---
# Extensions

An **extension** adds a feature to the client itself, for every world, rather than scripts for one game. Extensions are written in JavaScript on the same API your own scripts use, and they come as [[Libraries]]: downloaded on first run, not built into the program. A [[package|Packages]], by contrast, belongs to one world.

An installed extension was checked when it was downloaded: it is a signed release from the WaypointMU registry, and its checksum is recorded and checked again at every start.

## Switching extensions

```
/extensions                   list them, for the world in front
/extensions off myext         off in this world
/extensions on myext -g       on in every world
/extensions default myext     this world follows the global switch
/extensions reload myext      stop and start it again
```

An extension is on unless you switch it off. A world's own switch wins over the global one; `-g` (or running the command with no world) sets the global one. The list shows each extension's version, whether it is on and running in this world, where it was loaded from, whether it is signed, and the permissions it holds there.

The switches are kept in `~/.wpmu/extensions.json`, which both clients read. In the WaypointMU Client, Preferences, Extensions shows the same switches.

## What an extension may do

An extension is not limited to one world's sandbox the way a package is, but it still holds only the permissions it was given (see [[Security and permissions]]).

Extensions run under the same time limits as scripts, with a larger memory limit (`script_memory_ext`, 128 MiB by default). `/scripts off` stops them along with every other script, and with it the extension's windows.

## Developing an extension

```
/extensions dev myext ~/src/myext
/extensions reload myext
/extensions dev myext off
```

`dev` loads an extension from a folder of your own instead of the installed copy, so you can work on it: `reload` picks up your edits, and `dev <id> off` goes back to the installed copy. A development copy is unsigned and unchecked, and the list marks it so.

## See also

[[/extensions]], [[Libraries]], [[Packages]], [[JavaScript scripting]].
