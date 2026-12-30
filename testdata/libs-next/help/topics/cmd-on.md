---
title: /on and /emit
topics: /on, /emit, emit(), event_data(), events, user events
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /on and /emit

Raise your own events from one script and handle them in others.

## Usage

```
/on [def options] name [pattern] = body
/emit [-w<world>] name [data]
```

## Examples

```
/on loot = /echo got: %*
/on -p5 loot = /echo first
/emit loot a ruby
first
got: a ruby
```

The function `emit(name, data)` can pass lists and maps, and returns how many handlers ran:

```
/on hp = /echo hp is $[map_get(event_data(), "hp")]
/def report = /test emit("hp", map_new("hp", 42))
/report
hp is 42
```

## Details

* Unlike hooks, **every** matching handler runs, highest priority first.
* In the body, `event_data()` is the value that was sent and `%*` is its text.
* `/on` is short for `/def -h'user:name'`, so `/list`, `/undef`, `/purge`, `-p` and `-w` work on handlers.
* An event raised from inside its own handler stops after eight levels.

## Compatibility

Not in TinyFugue.

## See also

[[Hooks]], [[/hook]], [[/async and /await]], [[Lists, maps and containers]]
