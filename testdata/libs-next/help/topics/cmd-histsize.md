---
title: /histsize
topics: /histsize
section: Commands
order: 100
---
# /histsize

Shows or changes how many lines a history keeps.

## Usage

```
/histsize [-lgi] [-wworld] [size]
```

## Options

| Option | Meaning |
|---|---|
| `-g` | the global history (the default) |
| `-l` | the local history |
| `-i` | the input history |
| `-wworld` | that world's history; plain `-w` is the current world's |

## Examples

```
/histsize -i
/histsize -g 5000
```

```
% input history capacity is 100 lines.
% global history capacity changed to 5000 lines.
```

## Details

* Without a size it reports the capacity; with one it changes it. Shrinking a history drops its oldest lines at once.
* The starting sizes are 1000 lines for the global history, 100 for the local and input histories, and `%histsize` (1000 unless you change it) for each world's history, taken when the world's first line arrives. Setting `%histsize` therefore only affects worlds that have not received anything yet.
* The input history's capacity includes the empty entry for the line you are typing.
* Only one of `-l`, `-g`, `-i` and `-w` may be given. Returns the capacity, or 0 on an error.

## Compatibility

TinyFugue-compatible.

## See also

[[/recall]], [[/recordline]], [[History]], [[Special variables]]
