---
title: /foreach
topics: /foreach
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /foreach

Run commands once for each item of a list, set or queue, or each key and value of a map.

## Usage

```
/foreach name[,value] in expression %; commands %; /done
```

## Example

```
/def demo = \
    /foreach name,hp in map_new("orc", 12, "elf", 30) %; \
        /echo %name has %hp%; \
    /done
/demo
orc has 12
elf has 30
```

## Details

* The loop runs over a copy, so changing the container inside it does not affect the loop.
* `/break` leaves the loop, as in `/while`.

## Compatibility

Not in TinyFugue. For numbers use [[/for]].

## See also

[[Lists, maps and containers]], [[/while]], [[/for]]
