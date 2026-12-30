---
title: The Lua API
topics: lua api, wpmu lua api
section: Lua and JavaScript
order: 20
---
# The Lua API

Everything a Lua script can ask of the client is in one global table, `wpmu`. This page lists it. For loading scripts and how Lua fits with the rest, see [[Lua scripting]].

## Output and sending

| call | does |
|---|---|
| `wpmu.send(text [, world])` | send a line to the game; returns `true`, or `nil` and an error |
| `wpmu.echo(x [, world])` | show text on your screen only; `x` is a string, one span or a list of spans and strings |
| `wpmu.notify(title [, body])` | a desktop notification |
| `wpmu.log(text [, level])` | write to the client's log; `level` is `"info"`, `"warn"` or `"error"` |
| `wpmu.world()` | the name of the world the current line or event belongs to |
| `wpmu.now()` | seconds since 1970, with a fraction, from the client's clock |
| `wpmu.tf(code [, world])` | run one line of the scripting language, as if typed |
| `wpmu.front` | `"tui"` in wpmu, `"gui"` in the WaypointMU Client |

`world` defaults to the world of the line or event being handled; a timer remembers the world it was made in. `send`, `echo` and `tf` with no current world and no `world` argument raise an error. `print(...)` writes to the log.

### Spans and colours

A span is a table of styled text:

```
{s = "text", fg = 196, bg = "#202020", b = true}
```

`fg` and `bg` are a number from 0 to 255 (the 256-colour palette; 0 to 15 follow the theme) or a string `"#rrggbb"`. The other fields are `true` or absent: `b` bold, `dim`, `i` italic, `u` underline, `st` strike-through, `blink`, `rev` reverse; `link` makes the text a link to a web address. Any other colour value (`"red"`, `"#abc"`, `256`) is an error.

## Events: wpmu.on

`wpmu.on(event, fn [, priority])` calls `fn` when something happens and returns an id.

| event | `fn` receives |
|---|---|
| `line` | `{text, spans, world, prompt, live}` for every game line |
| `prompt` | the same, for prompts only |
| `connect`, `disconnect` | `{world, ...}` |
| `gmcp` | `{package, data, raw, world}`, `data` decoded from JSON |
| `input` | `{text, world}`; return `true` to swallow the line |
| `timer` | a table describing the tick |
| `gametype` | the world's game type was detected or changed |
| `var` | a variable of the scripting language changed: `wpmu.on("var", [pattern,] fn)`, `fn({name, value, old})`. Only your own scripts get it, not packages |

A `line` handler may change the line by returning a table: `{gag = true}` hides it, `{spans = ...}` replaces it, `{stop = true}` stops the handlers after this one. A gag does not stop later handlers. To change the spans, build a new table: editing `l.spans` in place is not seen.

```
wpmu.on("line", function(l)
  if l.text:find("spam") then
    return {gag = true}
  end
end)
```

`wpmu.remove(id)` (or `wpmu.cancel(id)`) removes a handler, trigger, alias or timer.

## Triggers

```
wpmu.trigger{
  match = "You are hit by * for * damage.",
  fn = function(m) wpmu.echo("ouch: " .. m[2]) end,
}
```

| field | meaning |
|---|---|
| `match` | the pattern (required) |
| `regex` | `true`: `match` is a regular expression, found anywhere in the line; otherwise a glob |
| `icase` | ignore case |
| `gag` | hide the line |
| `fg`, `bg`, `b`, `u` | highlight the line |
| `hilite` | `"line"` (default) colours the whole line, `"match"` only the matched text |
| `world` | only in this world |
| `priority` | higher runs first; default 0 |
| `fn` | called with the match, for live lines only |

A **glob** matches the whole line: `*` matches any text and is captured, `?` one character, `\*` and `\?` are themselves. A **regular expression** uses the same syntax as the scripting language's regexps: backreferences, lookaround and named groups `(?P<name>...)` work.

`fn(m)` gets `m[0]` (the whole match), `m[1]` and on (the captures; `""` for a group that did not take part), `m.named` (named groups), `m.text`, `m.world`, `m.live`, `m.spans` and `m.prompt`. It may return `{gag = true}`, `{spans = ...}` or `{stop = true}` as a line handler does.

Triggers and `line` handlers form one list, run by priority, highest first, then in the order they were made.

## Aliases

An alias acts on what you type, before it is sent:

```
wpmu.alias{
  match = "k *",
  fn = function(m) wpmu.send("kill " .. m[1]) end,
}
```

It takes the same `match`, `regex`, `icase`, `world` and `priority` fields. The alias handles the line (it is not sent) unless its function returns `false`; the first alias that handles a line wins. Lines starting with `/` are commands and never reach an alias.

## Timers

```
local id = wpmu.timer{every = 30, count = 5, fn = tick}
wpmu.after(2.5, function() wpmu.send("stand") end)
wpmu.cancel(id)
```

`every` and the delay of `after` are seconds; the shortest is 0.05. Without `count` a timer repeats until cancelled. A script may have 512 timers at once. A tick that fails is logged and the timer keeps going. Timers end when the script is reloaded.

`wpmu.sleep(ms)` pauses the running script for `ms` milliseconds and then carries on, without holding up anything else ([[Waiting in scripts]]).

## Variables: wpmu.var

| call | does |
|---|---|
| `wpmu.var.get(name [, default])` | read a value |
| `wpmu.var.set(name, value)` | store a value; `nil` deletes it |
| `wpmu.var.del(name)` | delete |
| `wpmu.var.keys()` | every name |

Values are strings, numbers, booleans, or tables of those; functions and tables that contain themselves are refused. All scripts of a world share these variables, so give yours a prefix. See [[Storing data]] for how long they last.

## Regular expressions: wpmu.regex

| call | returns |
|---|---|
| `wpmu.regex.match(pattern, text)` | `nil`, or a table with `[0]`, `[1]`... and `named` |
| `wpmu.regex.test(pattern, text)` | `true` or `false` |
| `wpmu.regex.replace(pattern, text, repl)` | the text with every match replaced; `$1` and `${name}` in `repl` |

## Windows and panels: wpmu.ui

A script can describe its own windows and docked panels. The WaypointMU Client draws them; wpmu keeps them but does not draw them.

```
wpmu.ui.window{id = "who", title = "Who", w = 300,
  body = {type = "button", text = "Refresh", send = "who"}}
wpmu.ui.panel{id = "room", title = "Room", dock = "right",
  body = {type = "text", bind = "gmcp:Room.Info.name"}}
wpmu.ui.update("who", {title = "Who (3)"})
wpmu.ui.close("who")
```

`window` (or `open`) floats; `panel` docks where the layout has room for script panels. `update` merges into the description, `close` removes one, `list` and `get` read them back. A script may have 32 at once, and they go when the script is unloaded.

A `body` is a tree of nodes, each `{type = ..., children = {...}}` with its own fields: `column`, `row`, `grid` (`columns`), `panel` (`title`, `collapsible`, `open`), `tabs`, `separator`, `heading` and `text` (`value`; `text` also `dim`, `bold`, `mono` or `bind`), `code`, `badge` (`tone` ok, warn or danger), `button` (`text`, `send`, `tip`, `disabled`), `table` (`columns`, `rows`, `empty`), `list` (`items`, `send` with `{name}`), `gauge` (`value`, `max`, `label`, `color`) and `input` (`placeholder`, `send` with `{value}`). Nothing in a description is code: a button's `send` is a line that goes through the normal input path, so an alias can answer it.

## Web requests: wpmu.http

```
wpmu.http.request("https://example.com/who.json", function(r, err)
  if err then wpmu.log("failed: " .. err) return end
  wpmu.log(r.status .. " " .. #r.body .. " bytes")
end)
wpmu.http.request("https://example.com/api", {method = "POST",
  headers = {["Content-Type"] = "application/json"},
  body = '{"x":1}'}, function(r, err) end)
```

The call returns `true` at once; the function runs later with a table `{status, reason, url, headers, cookies, body}` (for a 404 too), or with a message as its second value when no answer arrived. Only `https` works, plain `http` only for a game on your own computer that you allowed for development. Your own scripts may reach any host; a package needs the `net:<host>` permission, and you are asked the first time it reaches a host.

`wpmu.http.fetch(url [, opts])` is the same request written straight through: the script pauses until the answer arrives, and `fetch` returns the table (and the message when no answer arrived) ([[Waiting in scripts]]).

## The sandbox

Available: the base functions (`pairs`, `pcall`, `error`, `tostring`, `setmetatable`, `unpack`...), `string`, `table`, `math`, `coroutine`, and an `os` with only `time`, `date`, `clock` and `difftime`.

Not available: `io`, `debug`, `package`, the rest of `os`, `dofile`, `loadfile`, `string.dump`, `getfenv`, `setfenv`, `module` and native modules. `load` and `loadstring` work but compile into your own environment and refuse compiled chunks. `string.rep` results are limited to 4 MiB. `require("name")` loads `name.lua` (dots become folder separators) from your script's own folder.

## Live and replayed lines

A line is **live** when it has just arrived, and **replayed** when the client shows earlier text again (after reattaching to a session). On a replayed line, triggers still gag and colour it and `line` handlers still run (with `live` false), but trigger functions are not called, and `send`, `echo`, `notify`, `tf`, `var.set`, `timer` and the other calls that change something do nothing and return `false`. So: work out how a line looks in a `line` handler, and put actions in a trigger's `fn`.

## Limits

Every call into your script has a budget: 50 million Lua instructions by default, a time limit, and a ceiling on how much memory may be added during the call. Going over stops that call with an error in the log; the rest keep working. One long call into a built-in function (a slow pattern in `string.find`, for example) cannot be interrupted until it returns, so keep the patterns you run on game text simple. The settings are in [[Security and permissions]].

## Examples

Heal when hit points drop below 40%:

```
wpmu.trigger{
  match = "^HP: (\\d+)/(\\d+)", regex = true,
  fn = function(m)
    local hp, max = tonumber(m[1]), tonumber(m[2])
    local last = wpmu.var.get("last_heal", 0)
    if hp / max < 0.4 and wpmu.now() - last > 3 then
      wpmu.var.set("last_heal", wpmu.now())
      wpmu.send("cast heal")
    end
  end,
}
```

Colour only the word that matched:

```
wpmu.trigger{match = "treasure", regex = true,
  hilite = "match", fg = "#ffd700", bg = 52}
```

Keep a connection awake:

```
wpmu.on("connect", function()
  wpmu.timer{every = 300, fn = function() wpmu.send("") end}
end)
```

## More calls

The session, input line, key bindings, settings, databases and more are on [[Lua API: more calls]].

## See also

[[Lua scripting]], [[Lua API: more calls]], [[/lua]], [[Storing data]], [[Mudlet compatibility]], [[The JavaScript API]].
