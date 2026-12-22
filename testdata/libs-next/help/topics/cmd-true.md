---
title: /true, /false and /:
topics: /true, /false, /:
section: Commands
order: 100
---
# /true, /false and /:

Commands that do nothing except succeed or fail. `/true` and `/:` return 1, `/false` returns 0, and all three ignore their arguments.

## Usage

```
/true [anything]
/false [anything]
/: [anything]
```

## Examples

```
/true
/eval /echo %?
/false anything at all
/eval /echo %?
```

```
1
0
```

An endless loop that is left with `/break`:

```
/def waitloop = /let n=0%; \
  /while /true%; /do \
    /test ++n%; /if (n == 3) /break%; /endif%; \
  /done%; \
  /echo n=%n
/waitloop
```

```
n=3
```

A macro that exists only to be tested for, with a body that does nothing:

```
/def -i my_tools_loaded = /:
```

## Details

* The arguments are ignored, but in a macro they are still substituted first, so `/: $[1/0]` reports the division by zero.
* `/!command` runs a command and returns the opposite of its result: `/!false` returns 1. See [[/not]].
* They print nothing.

## Compatibility

TinyFugue-compatible. They come from the standard library; WaypointMU runs them natively.

## See also

[[/not]], [[/while]], [[/if]], [[/test]]
