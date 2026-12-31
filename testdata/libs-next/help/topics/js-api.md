---
title: The JavaScript API
topics: js api, javascript api, wpmu javascript api
section: Lua and JavaScript
order: 50
---
# The JavaScript API

A JavaScript script reaches the client through the global object `wpmu`. This page lists what is there today. For loading scripts and how JavaScript fits with the rest, see [[JavaScript scripting]].

Calls marked **async** return a promise: use `await` or `.then`. The others return at once.

## Lines: triggers and aliases

```
const h = wpmu.triggers.add({
  pattern: "^You have (\\d+) gold",
  fn: (m) => console.log("gold: " + m.groups[1]),
});
```

`wpmu.triggers.add(spec)` returns a handle. The spec:

| field | meaning |
|---|---|
| `pattern` | what to look for (required) |
| `fn` | called with `{line, groups, named}` (required) |
| `style` | `"regex"` (the default), `"substr"` (found anywhere), `"begin"` (the line starts with it) or `"exact"` (the whole line) |
| `kind` | `"line"` (the default), `"prompt"`, or `"alias"` for what you type |
| `nocase` | ignore case |
| `priority` | higher runs first |
| `shots` | fire this many times, then stop |
| `name`, `group` | labels for your own use |

`groups[0]` is the whole match and `groups[1]` on are the captures; `named` holds named groups. A regular expression has the same syntax as the scripting language's regexps, which is close to JavaScript's own: lookaround and named groups work. Every trigger that matches fires, highest priority first.

`wpmu.triggers.remove(h)` deletes one and `wpmu.triggers.enable(h, on)` switches one off or on.

Inside a trigger function:

| call | does |
|---|---|
| `wpmu.line.text()` | the text of the line (or of the typed line, in an alias) |
| `wpmu.line.gag()` | hide the line |
| `wpmu.line.replace(text)` | change the line; in an alias, change what is sent |

An alias may also return a string, which replaces the typed line. A JavaScript alias does not stop the line being sent.

## GMCP

| call | does |
|---|---|
| `wpmu.gmcp.get(path)` | the latest value at a path, such as `"Char.Vitals.hp"`, or `undefined` |
| `wpmu.gmcp.tree()` | everything received on this connection |
| `wpmu.gmcp.on(pkg, fn)` | call `fn` when `pkg` or anything under it arrives; `fn` gets the full package name |
| `wpmu.gmcp.send(pkg, data)` | send a GMCP message; `data` is any JSON value, or nothing |
| `wpmu.gmcp.supports.add(entry)` | add to the packages the client tells the game it supports |
| `wpmu.gmcp.supports.remove(entry)` | take one out again |
| `wpmu.gmcp.claim(prefix, fn)` | receive every message under `prefix` as `fn(pkg, data)` |
| `wpmu.gmcp.release(handle)` | end a `claim` |

```
wpmu.gmcp.on("Char.Vitals", () => {
  const hp = wpmu.gmcp.get("Char.Vitals.hp");
  if (hp < 20) console.warn("low hp: " + hp);
});
```

`gmcp.on`, `events.on` and `gmcp.claim` return a handle; `wpmu.events.off(handle)` and `wpmu.gmcp.release(handle)` end them.

## Events

| call | does |
|---|---|
| `wpmu.events.on(name, fn)` | call `fn` with the event's arguments |
| `wpmu.events.off(handle)` | stop |
| `wpmu.events.raise(name, ...args)` | raise an event for this world's scripts |

Scripts can raise events of their own to talk to each other.

## Timers

| call | does |
|---|---|
| `wpmu.timer.after(ms, fn)` | once, after `ms` milliseconds |
| `wpmu.timer.every(ms, fn)` | repeatedly |
| `wpmu.timer.cancel(handle)` | stop one |
| `wpmu.sleep(ms)` | **async**: settles after `ms` milliseconds; `await` it to pause ([[Waiting in scripts]]) |

`setTimeout`, `setInterval` and their `clear` partners are the same timers. The shortest is 10 ms; a script may have 256.

## The TinyFugue-compatible language

`wpmu.tf.eval(line)` runs one line of the scripting language as if typed in the script's world. Only your own scripts may call it (see [[JavaScript scripting]]).

## The screen

| call | returns |
|---|---|
| `wpmu.front` | `"tui"` in wpmu, `"gui"` in the WaypointMU Client |
| `wpmu.display()` | what the screen can do: the client, colour depth, size, UTF-8, screen reader, images, mouse and links |
| `wpmu.supports(name)` | whether a widget or feature can be shown here |

`wpmu.ui` builds windows, screens and widgets that both clients can show (in wpmu as text cells, in the WaypointMU Client as real windows). It comes with the program (it is part of cairn, the JavaScript library built into both clients), so there is nothing to install. Its interface may still change.

## Network and files

| call | does |
|---|---|
| `wpmu.fetch(url, opts)` | async: fetch an https address; resolves to `{text, sha256, fromCache}` |
| `wpmu.http.request(url, opts)` | async: any HTTP method (`{method, headers, body, maxSize}`); resolves to `{status, reason, url, ok, headers, cookies, text}`, for a 404 too |
| `wpmu.fs.read(path)`, `write(path, text)`, `list(path)`, `remove(path)` | async: the script's own files |

`fetch` takes `{sha256, maxSize}` in `opts` to check what arrives. Downloads are cached. A package needs the `net:<host>` permission for each host it fetches from; your own scripts do not. `http.request` asks you for that permission the first time a package reaches a host (once per host, however many requests are waiting); `fetch` needs it granted already. Plain `http` is refused, except for a game on your own computer that you allowed for development.

The file calls work in the script's private folder, one per script per world. See [[Storing data]].

## Storage

| call | does |
|---|---|
| `localStorage` | the browser's string store: `getItem`, `setItem`, `removeItem`, `clear`, `key`, `length` |
| `wpmu.store.get(key)`, `set(key, value)`, `delete(key)`, `keys(prefix)` | async: JSON values |
| `wpmu.store.db.query(sql, ...args)`, `exec(sql, ...args)` | async: a private SQLite database |

Each script has its own storage in each world, kept across restarts; `localStorage` holds up to 5 MiB. See [[Storing data]].

## Permissions

| call | does |
|---|---|
| `wpmu.perm.has(cap)` | whether the script holds a permission, such as `"net:example.org"` |
| `wpmu.perm.request(cap, why)` | async: ask for it; resolves to `true` or `false` |

See [[Security and permissions]].

## Logging and helpers

| call | does |
|---|---|
| `wpmu.log.info(text)`, `warn`, `error` | a line on your screen starting with `% js` |
| `console.log`, `info`, `warn`, `error` | the same, any values |
| `wpmu.crypto.sha256(text)` | the SHA-256 of a string, in hex |
| `wpmu.encoding.base64ToText(b64)` | decode base64 to text |

## Not available yet

`wpmu.commands.add`, `wpmu.head.on`, `wpmu.pkg.asset`, `wpmu.pkg.info`, `wpmu.session.send` and `wpmu.ui.notice` exist so scripts can test for them, but calling one throws an error. (To send a line from your own script or `/js`, use `wpmu.send(text)` or `wpmu.send(text, world)`; a package cannot call it.)

## More calls

The session, the input line, key bindings, settings, the clipboard, dialogs and more are on [[JavaScript API: more calls]].

## See also

[[JavaScript scripting]], [[JavaScript API: more calls]], [[/js and /loadjs]], [[Storing data]], [[Security and permissions]], [[The Lua API]].
