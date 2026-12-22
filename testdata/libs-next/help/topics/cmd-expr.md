---
title: /expr
topics: /expr
section: Commands
order: 100
---
# /expr

Evaluates an expression and prints its value: a calculator at the prompt, and a quick way to check what an expression gives before you
put it in a script.

## Usage

```
/expr expression
```

## Examples

```
/expr 6 * 7
/expr strlen("hello")
/expr "yes" =~ "yes"
/set base=4
/expr base * 2
/expr 7 / 2
/expr 7.0 / 2
```

```
42
5
1
8
3
3.5
```

## Details

* The value is printed, and is also the command's return value.
* Variables are written by name (`base`). Inside a macro, write the macro's parameters with `%` (`/expr %1 * 2`): `{1}` inside `/expr`
  does not see the calling macro's parameters.
* Text values print as they are; comparisons print 1 or 0.
* To compute a value without printing it, use `/test`; to put it into a line of text, use `$[...]`.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[/test]], [[Expressions]], [[Functions]], [[/return and /result]]
