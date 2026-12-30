---
title: Lua API: more calls
topics: lua api more, wpmu.session lua, wpmu.input lua, wpmu.keys lua, wpmu.settings lua, wpmu.db
section: Lua and JavaScript
order: 25
---
# Lua API: more calls

These calls are in the `wpmu` table next to the ones on [[The Lua API]]. Where the client cannot do something, a call returns `nil` and
a message instead of raising an error (a few raise, as noted).

## The session

| call | does |
|---|---|
| `wpmu.session.charset()`, `charsets()`, `set_charset(name)` | the connection's character set, the known ones, change it |
| `wpmu.session.character()` | the character name of the login |
| `wpmu.session.latency()` | the round-trip time |
| `wpmu.session.game_type()`, `set_game_type(type)` | the world's game type, see [[Game type]] |
| `wpmu.session.disconnect()` | close the connection |
| `wpmu.session.feed(data)` | feed text in as if the game sent it (refused while connected) |
| `wpmu.session.capture(cmds, opts)` | send commands quietly and collect the lines they produce; needs `session:capture` |

## The input line

`wpmu.input.get()` returns the text on the input line. `set(text)`, `append(text)`, `clear()` and `select()` change it.
`suggest(word)`, `unsuggest(word)` and `clearSuggestions()` manage extra Tab-completion words; `block(word)`, `unblock(word)` and
`clearBlocks()` words that are never offered; `completions()` returns `{suggest = {...}, block = {...}}`. Each answers `true`, or `nil`
and why not.

## Key bindings

Need the `input` permission; they raise an error when refused.

```
local id = wpmu.keys.bind("Ctrl+Shift+F5", function()
  wpmu.send("score")
end)
wpmu.keys.enable(id, false)
wpmu.keys.unbind(id)
```

The handler may also be a string, which is sent as if you typed it. A binding goes when the script is unloaded.

## Settings

| call | does |
|---|---|
| `wpmu.settings.get(name)`, `list()` | read the world's settings |
| `wpmu.settings.set(name, value)`, `unset(name)` | change one; only your own `scriptvar_` names and a few preferences |
| `wpmu.pkg.settings()` | a package's own settings, defaults filled in |
| `wpmu.pkg.settings.get(key)`, `set(key, value)`, `reset([key])`, `schema()` | read, change, reset, and the list the manifest declares |
| `wpmu.pkg.settings.on(fn)`, `off(id)` | be told when one changes: `fn(key, value)` |

## Databases

`wpmu.db.open(name)` opens a SQLite database of your own, kept in the world's data folder. The name is 1 to 64 letters, digits, `_`, `-`
and `.`. The calls wait for the answer.

| call | does |
|---|---|
| `db:query(sql, ...)` | the rows, each a table keyed by column name, and the column names |
| `db:exec(sql, ...)` | how many rows changed, and the last row id inserted |
| `db:rows(sql, ...)` | an iterator, for results too large to hold |
| `db:script(sql)` | run every statement (`BEGIN; ...; COMMIT`) |
| `db:close()` | close it (also done when the script ends) |

`?` marks a value to fill in from the arguments. Only the first statement of `query`, `exec` and `rows` runs; on an error you get `nil`
and SQLite's message.

## Other calls

| call | does |
|---|---|
| `wpmu.clipboard.set(text)`, `get()` | the system clipboard; only your own scripts, and the client may ask first |
| `wpmu.fs.watch(path, fn)`, `unwatch(handle)` | `fn(path)` when a file in the script's folder changes |
| `wpmu.http.download(url, path)` | save an answer to a file in the script's folder (64 MiB at most); needs `net:<host>` |
| `wpmu.items.add(kind, spec)`, `get`, `find`, `ancestors`, `enable`, `remove` | the world's item tree of triggers, aliases, timers and keys |
| `wpmu.world.gplus()` | what GMCP+ presents in this world now |

## See also

[[The Lua API]], [[Lua scripting]], [[JavaScript API: more calls]], [[Security and permissions]].
