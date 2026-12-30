---
title: /profile
topics: /profile
section: Commands
order: 100
---
# /profile

Measure which macros use the time.

## Usage

```
/profile on|off|reset|report [-s total|own|calls|statements|tries|name]
```

## Details

Turn profiling `on`, use the client, then ask for the `report`. `-s` chooses the sort order. `off` stops measuring and keeps the figures; `reset` discards them.

## Examples

```
/profile on
/profile report -s own
/profile off
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/script]], [[/list]]
