---
title: /not
topics: /not
section: Commands
order: 100
---
# /not

Runs a command and returns the opposite of its result: 1 if the command returned 0, and 0 otherwise. It is most useful as the
condition of an `/if` or `/while` that tests a command.

## Usage

```
/not command
```

## Examples

```
/def free = /if /not /ismacro %1%; /then /echo %1 is free%; \
  /else /echo %1 is taken%; /endif
/free lp
/free mything
```

```
lp is taken
mything is free
```

## Details

* The argument is run like `/eval` text: it is substituted once more and may contain several commands separated by `%;`. The result is
  the opposite of the last one.
* The argument is a command line. Plain text, such as `/not 5`, is sent to the game like any other line that does not start with `/`.
  To negate a value, use an expression: `$[!value]` or `/test !value`.
* `/!command` does the same job more simply, without the extra substitution: `/!ismacro nosuch` returns 1. Prefer it in new scripts.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[/true, /false and /:]], [[/eval]], [[/if]], [[/test]]
