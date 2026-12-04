---
title: /diaglog
topics: /diaglog, diaglog, diagnostics log, diagnostic log, wpstate_diaglog
section: Commands
order: 100
---
# /diaglog

Look at, open or clear the diagnostics log: the file where the client notes what went wrong (script errors, failed connections,
crashes) and what led up to it, so a problem can be reported after it happened. The log stays on your computer; it goes into a bug
report only if you leave it ticked there.

## Usage

```
/diaglog [status]
/diaglog open
/diaglog clear
/diaglog tail [N]
/diaglog level [off|errors|normal|verbose]
```

`/diaglog` shows the level, the folder, this client's log files with their sizes, and how many secrets were removed from what was
written. `open` shows the folder in your file manager (wpmu without a desktop, for example over SSH, prints where it is). `clear`
deletes this client's log files; the other client's stay. `tail` prints the last lines, 20 unless you give a number. `level` shows the
level, or sets it and remembers it for this client.

## Where it is

In the `diagnostics` folder of the data folder: `~/.wpmu/diagnostics/`, on Windows `%APPDATA%\WaypointMU\diagnostics\`, or
`diagnostics` in the folder `WPMU_HOME` names. Each client writes its own file per day: `tui-20261203.log` for wpmu and
`gui-20261203.log` for the WaypointMU Client. Files older than 14 days are deleted, and the oldest go first when the folder grows past
50 MB.

Each line is one entry: the date and time, the process number (`#4121`), how serious it is (`ERROR`, `WARN`, `INFO`, `DEBUG`, or
`CRASH`), what it is about (`conn`, `script`, `lib`, `boot`...), the world, and the message, for example
`... ERROR script  Nexus: [lua gauges] attempt to index a nil value`. A script error's stack follows on indented lines.

## How much it keeps

The variable `diaglog` sets the level:

| level | keeps |
|---|---|
| `off` | nothing |
| `errors` | errors, warnings and crashes |
| `normal` | and events: each start, connections, library installs and updates (the default) |
| `verbose` | and details: what scripts print, and the client's own notes |

```
/set diaglog=verbose
```

A `/set` holds for this session; put it in your startup file to have it every time. `/diaglog level verbose` (and, in the WaypointMU
Client, Preferences > General > Diagnostics) remembers the level for the client instead, as `wpstate_diaglog` ([[/wpstate]]); a
`/set diaglog` still wins over it.

## What is never in it

The log notes events, not your session: it never holds what you type or what the game sends. Passwords in `connect` and `create`
lines, `@password`, world definitions, GMCP logins, tokens, keys and passwords in web addresses are replaced by `[redacted]` before
anything is written, and the passwords of your saved worlds are replaced wherever they appear. Look at the file before you send it to
anyone all the same: a script error can quote a script's own text.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/bugreport]], [[Reporting a problem]], [[/wpstate]]
