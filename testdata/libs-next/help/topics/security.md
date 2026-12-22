---
title: Security and permissions
topics: security, permissions, perm, sandbox
section: Reference
order: 10
---
# Security and permissions

You run code from several places: your own macros and scripts, packages other people wrote, the client's extensions, and data a game sends. This page explains what each may do, how you allow more, and the limits that stop a runaway script without stopping your game.

## Who can do what

| code | may |
|---|---|
| your macros and triggers (the scripting language) | anything you can type: send, load and write files, run shell commands with `/sh` where the client has it |
| your own Lua scripts (`/lua`, `/loadlua`) | everything in their world's sandbox, plus https requests; no files, no programs |
| your own JavaScript (`/js`, `/loadjs`) | the sandbox, plus https fetches and `wpmu.tf.eval` |
| a package | its world's sandbox; anything more only with your permission |
| an extension | the permissions it was given; see [[Extensions]] |
| a game | send text and data; its layout packs and offered packages are checked first |

The **sandbox** of a world is what a script there gets without asking: that world's connection (sending, echoing, triggers, aliases, timers), its GMCP data, windows and widgets inside that world, and its own storage. What it never gets: another world's connection, variables or files; your files outside its own folder unless you grant them; running programs; your passwords or the world editor's login fields.

## Permissions

A permission is a name. These are the ones you may see:

| permission | allows |
|---|---|
| `net:<host>` | fetching from that host over https |
| `fs:read:<path>`, `fs:write:<path>` | reading or writing a folder |
| `notify` | desktop notifications |
| `gmcp:<package>` | reading and sending that GMCP package |
| `gmcp:supports` | changing the GMCP packages the client announces to the game |
| `ui:workspace` | opening a full-screen workspace |
| `worlds:all`, `ui:client` | acting in every world, or on the client's own menus: extensions only |
| `process` | running a program: never for a package |
| `input` | the input line and key bindings |
| `session:capture`, `session:send`, `session:reconnect` | quiet reads, sending to a named world, reconnecting |
| `clipboard:read`, `clipboard:write` | the system clipboard: only your own scripts and extensions may read it |
| `ui:menu`, `ui:arrangement`, `ui:worlds` | script menu items, screen arrangements, the world list (extensions) |
| `speech:listen`, `speech:speak` | the microphone and speaking |

Scripts can check a permission (`wpmu.perm.has`) and ask for one (`wpmu.perm.request`); a package's call that needs one it lacks fails with a permission error.

### The WaypointMU Client asks

When a package or extension asks for a permission it does not hold, the WaypointMU Client asks you, naming the world, the package, who signed it (or "unsigned") and the permission:

* **Allow once**: for this session;
* **Always allow in this world**: remembered;
* **Deny**: refused for the rest of this session, so the package cannot nag; it may ask once again next time.

Remembered answers are kept in `client-grants.json` in the data folder and listed in Preferences, Security, where you can revoke each one. A grant belongs to one package with one signer (or, unsigned, one exact version): a new signer or a changed unsigned package starts without grants.

### wpmu asks too

In wpmu a waiting question shows as rows just above the status line, for the world in front, until it is answered. Answer with the key shown in the row or press its button with the mouse; the choices are yes or no, and for a permission also "always" (this world) and "every world". Only keys and clicks you make yourself count: a script cannot answer for you.


## Script limits

Every call into Lua or JavaScript (a trigger, a handler, a timer tick, loading a file) runs under limits. Your TinyFugue macros have no time limit, only the language's own `max_iter` and `max_recur`, as in TinyFugue.

| setting | default | limits |
|---|---|---|
| `script_soft_deadline` | 100ms | a call longer than this is logged with its name |
| `script_deadline` | 1s | a call longer than this is stopped with an error |
| `script_alias_deadline` | 5s | the same for an alias acting on what you typed |
| `script_load_deadline` | 5s | loading a script or package |
| `script_memory` | 64M | memory: per JavaScript script; for Lua, how much may be added during one call |
| `script_memory_ext` | 128M | memory for an extension |
| `lua_max_instructions` | 50000000 | Lua instructions in one call |
| `script_breach_max` | 3 | hard breaches before a JavaScript script is switched off... |
| `script_breach_window` | 60s | ...within this time |
| `mudlet_max_windows` | 1000 | Mudlet windows a world may have |
| `mudlet_max_nodes` | 5000 | elements in a world's Mudlet windows |
| `mudlet_ui_rate` | 20000 | changes to Mudlet windows per second (not counted while a package installs or loads) |
| `script_max_waits` | 256 | scripts paused at once in a world ([[Waiting in scripts]]) |
| `script_max_waits_package` | 64 | scripts of one package paused at once |
| `script_max_wait_time` | 1h | how long one run of a script may pause in all |
| `lua_debug_reflection` | off | Mudlet Lua's debug reflection functions (`debug.getupvalue`, `setupvalue`, `setlocal`, `getfenv`, `setfenv`, `setmetatable`): with them one package can read and change another's variables in the world's shared Lua state. Turn on only for a package you trust that needs them |

Times are written like `250ms`, `2s` or `1m` (a bare number is milliseconds); sizes like `64M` or `1G`.

* **wpmu**: `/set script_deadline=2s` changes a limit for every world (put it in your startup file to keep it); `/worldset mymud script_memory=128M` for one world. A value that does not make sense keeps the default, with a note.
* **The WaypointMU Client**: Preferences, Advanced, Script limits, for all worlds or, at the top of the window, for this world.

A call that goes over a hard limit is stopped and reported; the client and your other scripts keep running. Text play is never stopped by a script.

## The kill switch

```
/scripts off              stop every Lua and JavaScript state
/scripts off -w mymud     only in one world
/scripts on               start them again
/scripts                  show what is off
```

It stops scripts, packages and extensions; your TinyFugue macros keep running. See [[/scripts]].

## What is checked before code arrives

* **Libraries** (tf-lib, cairn-tf, help, mudlet-lua) are signed releases; their checksums are recorded when they are downloaded and checked at every start. See [[Libraries]].
* **WaypointMU packages** (`.wpk`) install only when the package registry vouches for that exact release.
* **Mudlet packages** carry no signature, so wpmu shows what one contains and asks before installing it. A package a game offers is ignored unless you change `mudlet_push`. See [[Packages]].
* **Connections**: TLS certificates are checked by default (TinyFugue does not check them); a self-signed one can be pinned. See [[Connecting to a game]], "Certificates".

## See also

[[Lua scripting]], [[JavaScript scripting]], [[Packages]], [[Extensions]], [[/scripts]], [[Storing data]].
