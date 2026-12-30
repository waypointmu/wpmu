---
title: /async and /await
topics: /async, /await, op_sleep(), op_capture(), op_http(), op_call(), op_cancel(), waiting in tfscript
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /async and /await

Wait for something to finish (a timer, the game's answer, a web request) without stopping the client.

## Usage

```
/await [-t<seconds>] [-d] [name :=] operation
/async [-t<seconds>] [-d] [-o] macro operation
```

`/await` pauses the macro until the operation ends. `/async` carries on at once and runs `macro` when it ends.

## Operations

| operation | waits for | result |
|---|---|---|
| `op_sleep(seconds)` | time | empty |
| `op_capture(commands)` | the game's answer to the commands | the lines |
| `op_http(url)` | a web request | `status`, `headers`, `body` |
| `op_call(language, "module#name", ...)` | a Lua or JavaScript function | its value |

`op_capture` hides the answer from the screen and from triggers. Apart from `op_sleep`, an operation needs the client to do the
work: `op_capture` and `op_http` work in wpmu and in the WaypointMU Client (the web client has no `op_http`). Where the
client cannot, the result says so with `ok` 0.

`op_http()` follows no redirect to another host. A plain `http://` address needs `/set cmcp_dev_loopback_http=on`; otherwise
use `https://`.

## Examples

```
/def slow = get lamp%; /await op_sleep(2)%; light lamp
```

`/slow` sends `get lamp`, and `light lamp` two seconds later.

```
/def finished = /echo finished, ok=%1
/def go = /async finished op_sleep(5)%; /echo waiting
/go
waiting
finished, ok=1
```

A time limit:

```
/def late = \
    /await -t1 r := op_sleep(5)%; \
    /echo $[map_get(r, "ok")] $[map_get(r, "reason")]
/late
0 timeout
```

## Details

* The result of `/await` is a map with `ok` (1 or 0), `reason` (empty, `timeout`, `cancelled`, `disconnected`, `refused` or
  `error`) and `result`. `%?` is `ok`. In the macro `/async` runs, `%1` is `ok` and `event_data()` is that map ([[Lists, maps and containers]]).
* `-t` sets a time limit, `-d` cancels if the world disconnects, `-o` (`/async`) keeps answers in the order asked. Operations other
  than `op_sleep` stop after 30 seconds unless you say otherwise. `op_cancel(handle)` ends one.
* Locals, arguments and captures are kept while waiting. Globals, the current world and the screen may have changed, so look again.
* `/await` is refused with `cannot wait here` inside a function call, `$(...)`, a pipe, and a trigger that gags or rewrites its
  line. Use `/async` there.

## Compatibility

Not in TinyFugue.

## See also

[[/on and /emit]], [[/try]], [[/ondone]], [[/repeat]]
