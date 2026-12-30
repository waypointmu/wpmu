---
title: Mudlet compatibility
topics: mudlet, mudlet mode, mudlet packages
section: Lua and JavaScript
order: 30
---
# Mudlet compatibility

Many games publish scripts and interfaces for Mudlet, another MU* client. In wpmu, a world can run **Mudlet's own Lua library** so those scripts work: `cecho`, `tempTrigger`, the `gmcp` table, Geyser windows and Mudlet packages. This is Mudlet mode. It is per world and off by default; other worlds and the scripting language are not affected.

Both clients run Mudlet mode, with the same library. The commands on this page are wpmu's; in the WaypointMU Client the world's Lua mode is a setting of the world in its editor.

## Turning it on

```
/worldset mymud lua_mode=mudlet
```

That world's Lua state stops and starts again in Mudlet mode the next time it is needed (a `/lua` or `/loadlua`, or a package when the world connects). `lua_mode=native` (the default) turns it off. Any other value is refused with a note and the world runs native Lua.

Mudlet mode needs the **mudlet-lua** library, Mudlet's Lua files, unmodified (see [[Libraries]]). wpmu looks for it in this order: the folder in `/set mudlet_lua_dir`, the environment variables `WPMU_MUDLET_LUA` and `WPMU_SCRIPTLIBS`, the installed library folder, then the copy downloaded into `~/.wpmu/libs`. Without it wpmu says so once and the world's Lua stays native.

## What you get

In a Mudlet-mode world, `/lua`, `/loadlua` and installed packages run in Mudlet's environment:

```
/lua cecho("<green>Hello<reset> from <b>Mudlet</b> code\n")
/lua tempTrigger("You are hungry", [[send("eat bread")]])
```

* **Output**: `echo`, `cecho`, `decho`, `hecho`, `insertText`, links and popups.
* **The line cursor**: `selectString`, `selectCaptureGroup`, `replace`, `setFgColor`, `setBgColor`, `setBold`, `deleteLine` and the rest, acting on the game line a trigger matched.
* **Triggers, aliases and timers**: temporary ones (`tempTrigger`, `tempRegexTrigger`, `tempBeginOfLineTrigger`, `tempExactMatchTrigger`, `tempAlias`, `tempTimer`) with `killTrigger`, `enableTrigger` and the like, and the permanent ones a package brings. `matches`, `multimatches`, `line` and `command` are set as Mudlet sets them.
* **Sending**: `send`, `sendAll`, `expandAlias`.
* **Events**: `raiseEvent`, `registerAnonymousEventHandler` and Mudlet's own events.
* **GMCP**: the `gmcp` table, `sendGMCP`, and the `gmcp.*` events.
* **Windows**: miniconsoles, labels, gauges, user windows, command lines and Geyser (`Geyser.Label`, `Gauge`, `MiniConsole`, `HBox`, `VBox`, `Container`, `UserWindow`, `Adjustable.Container`). wpmu draws them over the output at their positions (8 by 16 pixels to a character cell), with their stylesheet's colours, borders and alignment. Fonts, sizes and images are the terminal's; an image shows as its file name. `setBorderTop` and the other borders move the game text inside them, and a click on a label with a click callback runs it.
* **The clipboard**: `setClipboardText` and `getClipboardText`.
* **Mudlet's Lua helpers**: everything Mudlet itself writes in Lua (string and table utilities, Geyser...) works as far as the functions under it do.

Mudlet triggers see each game line after the scripting language's triggers, can recolour or replace it, and what they echo appears after it. A line you type reaches Mudlet aliases after the scripting language has seen it; lines starting with `/` never do.

## Files

A Mudlet script sees one folder as its home: `getMudletHomeDir()` returns `/profile`, which is `~/.wpmu/mudlet/<world>` on your disk. `io.open`, `table.save`, `table.load` and `lfs` work inside it; a relative path is relative to it. Mudlet's own library files can be read at `/mudlet-lua`. Nothing else on your disk can be reached. An installed package is held to its own folder, `/profile/<name>`, unless you grant it more with `/package grant` (see [[Packages]]).

## Packages

`/package install` installs Mudlet packages (`.mpackage`, `.zip` and `.xml`) into a Mudlet-mode world, and `/mudletrepo` browses Mudlet's public package repository. A game can also offer its own package; by default that offer is refused. See [[Packages]], [[/package]] and [[/mudletrepo]].

## What is not supported

* **Running programs**: `os.execute`, `io.popen` and `spawn` raise an error, always.
* **The mapper and sounds**: not supported yet. Calling one of their functions raises an error that names the function, for example `getRoomName: not supported yet in WaypointMU`, which `pcall` can catch. The calls that place a map window (`createMapper`, `Geyser.Mapper`) only log that the map stays empty, so an interface with a map box still builds.
* **Web requests and databases work**: `getHTTP` and the other HTTP calls, `downloadFile`, and `luasql.sqlite3`, so Mudlet's `db:` library runs.
* Some functions Mudlet keeps for its own internals, and Discord, are not offered at all.

No function fails silently: a missing one is always a Lua error.

## Telling WaypointMU from Mudlet

A script can check `mudlet.supports.waypointmu`, which is `true` here, to do something different from what it does in Mudlet.

## See also

[[Lua scripting]], [[Packages]], [[/worldset]], [[Libraries]], [[Security and permissions]].
