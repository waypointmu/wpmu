---
title: /on and /emit
topics: /on, /emit
section: Commands
order: 100
---
# /on and /emit

Named events of your own: one script announces something, any number of others react to it.

## Usage

```
/on [-w<world>] name [pattern] = body
/emit [-w<world>] name [data]
```

## Details

* `/on` defines a hook on the event `name`. It is short for `/def -h'user:name pattern' = body`, so `/list` shows it and `/undef` removes it. With `-w` it only reacts to events of that world.
* `/emit` raises the event with the text `data` in the current world, or in the world named by `-w`. Inside the body, `event_data()` gives the data.

## Examples

```
/on loot = /echo found: $[event_data()]
/emit loot a silver key
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/def]], [[/hook]], [[/trigger]]
