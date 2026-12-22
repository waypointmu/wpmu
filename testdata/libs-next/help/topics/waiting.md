---
title: Waiting in scripts
topics: waiting, wait(), wpmu.sleep, sleep(), waitForEvent(), wpmu.http.fetch
section: Lua and JavaScript
order: 25
---
# Waiting in scripts

A script can pause in the middle and carry on later, without freezing anything else: while it waits, every world, every other script, your typing and the screen go on as usual.

## Lua

```
tempTrigger("You feel tired", function()
  send("sit")
  wait(2000)              -- Mudlet's wait: milliseconds
  send("sleep")
end)

wpmu.trigger{match = "storm", fn = function()
  wpmu.sleep(500)         -- the same, in WaypointMU's own API
  local r, err = wpmu.http.fetch("https://example.com/weather.json")
  if r then wpmu.echo(r.body) end
end}
```

* `wait(ms)` (Mudlet scripts) and `wpmu.sleep(ms)` pause for `ms` milliseconds and return nothing.
* `waitForEvent(name [, ms])` (Mudlet scripts) pauses until the event is raised and returns the event's name and arguments, or `nil` and a message after `ms` (3000 by default). Mudlet itself only offers it in its test mode.
* `wpmu.http.fetch(url [, opts])` pauses until the answer arrives and returns what [[wpmu.http.request|The Lua API]] hands its function.

The script's local variables are kept. In a Mudlet trigger, `matches`, `multimatches`, `line` and `command` are what they were when the trigger fired, even if other lines arrived meanwhile.

A pause cannot happen everywhere. These raise an error that says `can't be used here`, instead of waiting:

* inside `pcall`, a metamethod, a `for ... in` iterator function, a `table.sort` comparison or a `string.gsub` function (plain Lua refuses the same);
* in a coroutine your script made itself (yield from it instead);
* in a handler that another script's `raiseEvent` called;
* in a Lua function used as a trigger condition, which has to answer at once.

A trigger or alias that pauses has already returned, so what it returns after the pause is not used.

## JavaScript

```
wpmu.triggers.add({pattern: "You feel tired", fn: async () => {
  wpmu.send("sit");
  await wpmu.sleep(2000);
  wpmu.send("sleep");
}});
```

`wpmu.sleep(ms)` returns a promise that settles after `ms` milliseconds. Every other async call (storage, `http.request`) pauses the same way.

## The scripting language

The TinyFugue-compatible language has no pause; `/repeat` and timers do things later ([[Processes|/repeat]]).

## Limits

| setting | default | what it limits |
|---|---|---|
| `script_max_waits` | 256 | scripts paused at once in a world |
| `script_max_waits_package` | 64 | scripts of one package (or your own) paused at once |
| `script_max_wait_time` | 1h | how long one run of a script may pause in all |

Over a limit, the pause is a script error. Each stretch a script runs between pauses has the usual time, instruction and memory limits ([[Security and permissions]]).

A paused script is dropped, and never carries on, when its package is disabled or removed, its script is reloaded, the world is closed or its scripts are reloaded, or (Mudlet scripts) the world's Mudlet scripts were turned off after repeated limit breaches.
