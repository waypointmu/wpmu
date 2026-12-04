---
title: /rand
topics: /rand
section: Commands
order: 100
---
# /rand

Prints a random whole number. In scripts the function `rand()` is more useful, since it gives the number back instead of printing it.

## Usage

```
/rand
/rand n
/rand low high
```

| Form | Gives |
|---|---|
| `/rand` | any non-negative number (a very large range) |
| `/rand n` | a number from 0 to `n - 1` |
| `/rand low high` | a number from `low` to `high`, both included |

## Examples

```
/rand 6 6
/rand 1
```

```
6
0
```

Rolling dice and picking one of several choices in a macro:

```
/def dice = /echo You roll $[rand(1, 6)] and $[rand(1, 6)].
/dice
/def wander = /send $[nth(rand(3) + 1, "north", "south", "east")]
```

`/dice` prints something like `You roll 4 and 1.`; `/wander` sends one of the three directions.

## Details

* More than two numbers prints `% rand: too many arguments`.
* The numbers are not suitable for anything secret.
* For a trigger that only fires some of the time, `/def -c` is simpler than testing `rand()`.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[Math functions]], [[/def]], [[Expressions]]
