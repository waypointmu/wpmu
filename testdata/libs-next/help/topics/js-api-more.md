---
title: JavaScript API: more calls
topics: js api more, wpmu.session, wpmu.sessions, wpmu.input, wpmu.keys, wpmu.settings, wpmu.clipboard, wpmu.dialog, wpmu.msdp
section: Lua and JavaScript
order: 55
---
# JavaScript API: more calls

These calls are on the `wpmu` object next to the ones on [[The JavaScript API]]. **async** calls return a promise. A call the client cannot
do throws an error that says so (for example "settings are not available in this client"). Calls that need a permission fail with a
permission error unless the script holds it: your own scripts are not held back, a package needs the permission its manifest asks
for ([[Security and permissions]]).

## The session

| call | does |
|---|---|
| `wpmu.session.charset()` | the character set of the connection |
| `wpmu.session.charsets()` | the character sets the client knows |
| `wpmu.session.setCharset(name)` | change it (not for packages) |
| `wpmu.session.character()` | the character name of the login |
| `wpmu.session.latency()` | the measured round-trip time |
| `wpmu.session.gameType()`, `setGameType(type)` | the world's game type, see [[Game type]] (`setGameType` is not for packages) |
| `wpmu.session.disconnect()` | close the connection (not for packages) |
| `wpmu.session.feed(data, opts)` | feed bytes in as if the game sent them (not for packages) |
| `wpmu.session.capture(cmds, opts)` | **async**: send commands quietly and resolve to the lines they produced; needs `session:capture` |
| `wpmu.session.reconnect(opts)` | **async**: close and connect again; client-level extensions only |
| `wpmu.sessions.send(world, text)` | send a line to a named world; client-level extensions only |
| `wpmu.sessions.capture(world, cmds, opts)`, `wpmu.sessions.reconnect(world, opts)` | the same for a named world |

`capture` options are `{timeout, accept, reject, visible, marker, color}`; with `color` each line comes back as styled runs.

## The input line

Needs the `input` permission.

| call | does |
|---|---|
| `wpmu.input.get()` | the text on the input line |
| `wpmu.input.set(text)`, `append(text)`, `clear()`, `select()` | change it |
| `wpmu.input.suggest(word)`, `unsuggest(word)`, `clearSuggestions()` | add or remove Tab-completion words |
| `wpmu.input.block(word)`, `unblock(word)`, `clearBlocks()` | words Tab completion never offers |
| `wpmu.input.completions()` | the suggested and blocked words |

## Key bindings

Needs the `input` permission.

| call | does |
|---|---|
| `wpmu.keys.bind(chord, handler)` | bind a chord such as `"Ctrl+Shift+F5"` (modifiers Ctrl, Alt, Shift, Meta) to a function, or to a command string that is sent as if you typed it; returns an id |
| `wpmu.keys.enable(id, on)` | switch a binding on or off |
| `wpmu.keys.unbind(id)` | remove it |

The newest enabled binding of a chord wins. Bindings go when the script is unloaded.

## Settings

| call | does |
|---|---|
| `wpmu.settings.get(name)`, `list()` | read the world's script-visible settings |
| `wpmu.settings.set(name, value)`, `unset(name)` | change one; only your own `scriptvar_` names and a few preferences are allowed |
| `wpmu.pkg.settings()` | a package's own settings as the user set them |
| `wpmu.pkg.settings.get(key)`, `set(key, value)`, `reset(key)`, `schema()` | read, change, reset, and the list declared in the manifest |
| `wpmu.pkg.settings.on(fn)`, `off(handle)` | be told when one changes |

## MSDP

| call | does |
|---|---|
| `wpmu.msdp.get([name])` | the latest value of an MSDP variable, or an object of all of them |
| `wpmu.msdp.on(fn)`, `off(handle)` | `fn(name, value)` for each variable the game reports |
| `wpmu.msdp.send(name, value)` | send one variable; fails if the game has not agreed to MSDP |

These need the `gmcp:MSDP` permission (except `off`). `wpmu.gmcp.replayed(name)` tells whether a GMCP value arrived before the script
started and nothing newer has come.

## Dialogs, clipboard and items

| call | does |
|---|---|
| `wpmu.dialog.prompt({title, label, value})` | **async**: ask for a line of text; `null` if cancelled |
| `wpmu.clipboard.set(text)`, `get()` | the system clipboard; only your own scripts and extensions, and the client may ask you first |
| `wpmu.items.add(kind, spec)`, `get`, `find`, `ancestors`, `enable`, `remove` | the world's item tree of triggers, aliases, timers and keys; for standard packages, needs `send`, `lines` and `input` |
| `wpmu.fs.watch(path, fn)`, `wpmu.fs.unwatch(handle)` | `fn` runs when a file in the script's own folder changes (checked about once a second, 32 files at most) |
| `wpmu.http.download(url, path)` | **async**: save an answer to a file in the script's folder (64 MiB at most); needs `net:<host>` |
| `wpmu.stats()` | how many triggers, aliases and timers this world's JavaScript has |

## Client extensions only

`wpmu.worlds.list()`, `get(name)`, `getField(name, id)`, `setField(name, id, value)` and `wpmu.worlds.fields.register(spec)` read the
world list and add fields to the world editor. They need the `ui:worlds` permission, which only the program's own extensions hold.
`wpmu.exec.allow`, `allowed`, `remove` and `run` run programs you have allowed one by one; they are for those extensions too.

## See also

[[The JavaScript API]], [[JavaScript scripting]], [[Lua API: more calls]], [[Security and permissions]].
