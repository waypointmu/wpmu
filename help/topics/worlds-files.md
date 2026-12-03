---
title: Worlds and world files
topics: gtf-worlds, world-files, worldfile, wpmu-worlds
section: Using wpmu
order: 10
---
# Worlds and world files

A world is a name with an address and, optionally, a character and password. wpmu keeps the worlds you define in memory; a **world file** is how they survive between sessions.

## Defining and changing worlds

| command | does |
|---|---|
| `/addworld name host port` | define a world (or redefine one with the same name) |
| `/addworld name char pass host port` | the same, with a login |
| `/addworld -x name host port` | a world that uses TLS |
| `/listworlds` | show the defined worlds |
| `/renameworld old new` | give a world another name |
| `/unworld name` | forget a world |

The complete options (world types, a login file, a source address and more) are in the TinyFugue manual: `/help tf /addworld`.

## Saving and loading

```
/saveworld              write every world to the world file
/loadworld              read the world file
```

The world file is `worlds.tf` in wpmu's data folder (`~/.wpmu/worlds.tf`; on Windows `%APPDATA%\WaypointMU\worlds.tf`), the world list wpmu and the WaypointMU Client share. If you already have TinyFugue's `~/tiny.world` and no `worlds.tf` yet, `~/tiny.world` stays the world file and nothing is moved; to share it, `/saveworld ~/.wpmu/worlds.tf` once. Redefine the macro `WORLDFILE` to use another (for example `/def WORLDFILE = ~/mine.world` in your startup file). It is a plain text file of `/test addworld(...)` lines and wpmu writes it readable by you alone, because it holds passwords in clear text. You may edit it by hand.

**wpmu reads the world file at startup**, after your startup file, so the worlds you saved with `/saveworld` are there every time without any setup. (TinyFugue leaves that to a `/loadworld` line in the startup file; a `/loadworld` of your own still works and does no harm.) Worlds your startup file defines come first, so they are the ones wpmu connects to when you name no world. `-f` skips the world file along with the startup file.

This step is a macro in wpmu's own library, `gtf_startup`, written in the language. To turn it off, put `/undef gtf_startup` in your startup file; to change it, define your own. See [[Configuration and startup files]]. Worlds can also be defined directly in `~/.tfrc` with `/addworld` lines if you prefer one file.

## Per-world settings: /worldset

```
/worldset                          list every world's settings
/worldset Nexus                    list one world's settings
/worldset Nexus script_memory=128M localEcho=on
/worldset Nexus notes="red alert"  values with blanks in double quotes
/worldset -r Nexus localEcho       remove one
```

TF world records have fixed fields, so settings TF has no slot for (script limits, and later layouts, sound and more) are kept per world in `~/.wpmu/worldsets.tf`, written by `/worldset` and loaded after your startup file. Your world file stays plain TinyFugue. `-f` skips it along with the startup file.

## When a remote client edits worlds

If you use the [[Squatter]] with SquatClient, the app can add, change and remove your worlds. wpmu then rewrites the world file the way `/saveworld` would (turn that off with `squatter_world_save=off`). If the file on disk was not written by wpmu, for instance because you edited it by hand, wpmu first keeps a copy named `tiny.world.gtf-bak-<date>-<time>`, and it keeps the five newest of those.

See also: [[Connecting to a world]], [[Files and folders]].
