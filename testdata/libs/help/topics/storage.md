---
title: Storing data
topics: storage, localstorage, wpmu.store, store
section: Lua and JavaScript
order: 60
---
# Storing data

Scripts often need to remember things: a counter, a list of friends, the last time you healed. Each language has its own place for that, and they last for different lengths of time. This page says which is which.

| where | language | lasts |
|---|---|---|
| variables (`/set`) | the scripting language | until you quit |
| your startup file, `/save` files | the scripting language | on disk |
| files (`tfopen()`, `/log`) | the scripting language | on disk |
| `wpmu.var` | Lua | until the world's Lua stops |
| `wpmu.db` | Lua | on disk |
| the Mudlet home folder | Lua in Mudlet mode | on disk |
| `localStorage`, `wpmu.store`, `wpmu.fs` | JavaScript | on disk |

## The scripting language

Variables set with `/set` (and macros made with `/def`) live in memory and are gone when you quit. To keep settings, put the `/set` and `/def` lines in a startup file ([[Startup files]]), or write your macros to a file with `/save` and read them back with `/load` ([[/save and related]], [[/load and related]]).

For data a script collects, the file functions write and read your own files: see [[Files and streams]].

## Lua: wpmu.var

```
wpmu.var.set("kills", wpmu.var.get("kills", 0) + 1)
wpmu.echo("kills so far: " .. wpmu.var.get("kills"))
```

`wpmu.var` holds strings, numbers, booleans and tables of those. Every script of the world shares it, so use a prefix for your names (`"myheal.last"`). One value may be up to 64 KiB of JSON, and a world may hold 10,000 values.

The values survive `/lua_reload`, so a script can be edited and reloaded without losing its data. They are kept in memory: they are gone when you quit, when `/scripts off` stops the world's Lua, and when the world's Lua mode changes. Native Lua cannot write files; to keep something on disk, keep it in a SQLite database with `wpmu.db` ([[Lua API: more calls]]), or hand it to the scripting language with `wpmu.tf`.

See [[The Lua API]].

## Lua in Mudlet mode

A Mudlet-mode world has a home folder of its own on disk, `~/.wpmu/mudlet/<world>` (on Windows under `%APPDATA%\WaypointMU`). Its scripts see it as `/profile`, the value of `getMudletHomeDir()`, and Mudlet's usual ways of saving work there: `table.save` and `table.load`, `io.open` and `lfs`. Mudlet's `db:` database works too: it is a SQLite file kept in the world's data folder. Each installed package has its own folder inside it and is held to that folder unless you grant it more. See [[Mudlet compatibility]] and [[Packages]].

## JavaScript

The JavaScript API has three kinds of storage, each private to one script in one world and kept across restarts:

* `localStorage`, the browser's string store: `setItem`, `getItem`, `removeItem`, `clear`, `key` and `length`, up to 5 MiB, with a `QuotaExceededError` beyond that;
* `wpmu.store.get`, `set`, `delete` and `keys`: JSON values, returning promises;
* `wpmu.store.db.query` and `exec`: a private SQLite database.

The script's files (`wpmu.fs.read`, `write`, `list`, `remove`) are kept next to them. Everything is on disk in the data folder, under `js-storage/<world>/`, one folder per script; both clients use the same one, so a script finds its data whichever client you play in. Another script, another world and the game cannot read it. See [[The JavaScript API]].

## Where the data folder is

Everything the clients keep is in the data folder, `~/.wpmu` (on Windows `%APPDATA%\WaypointMU`); the environment variable `WPMU_HOME` names another. Both clients use the same folder.

## See also

[[Variables]], [[Files and streams]], [[The Lua API]], [[The JavaScript API]], [[Mudlet compatibility]].
