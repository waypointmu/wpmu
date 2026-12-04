---
title: /break
topics: /break
section: Commands
order: 100
---
# /break

Leaves a `/while` or `/for` loop early, so the macro carries on after the loop's `/done`.

## Usage

```
/break [count]
```

`count` (default 1) is how many nested loops to leave.

## Examples

```
/def hunt = \
  /let i=0%; \
  /while (1) \
    /test ++i%; \
    /if (i == 3) /break%; /endif%; \
    /echo swing %i%; \
  /done%; \
  /echo stopped at %i
/hunt
```

```
swing 1
swing 2
stopped at 3
```

Leaving two loops at once:

```
/def grid = \
  /let r=0%; \
  /while (++r <= 3) \
    /let c=0%; \
    /while (++c <= 3) \
      /if (c == 2 & r == 2) /break 2%; /endif%; \
      /echo %r,%c%; \
    /done%; \
  /done%; \
  /echo out
/grid
```

```
1,1
1,2
1,3
2,1
out
```

## Details

* `/break` inside an `/if` leaves the loop around the `/if`, not just the `/if`.
* Used outside any loop, `/break` ends the running macro, like `/return` with no value.
* It works the same in a `/for` loop: `/for i 1 9 /if (i == 3) /break%%; /endif%%; /echo %%i` (in a macro) prints 1 and 2.
* To leave the whole macro from inside a loop, use `/return`.

## Compatibility

TinyFugue-compatible.

## See also

[[/while]], [[/for]], [[/return and /result]], [[/exit]]
