---
title: /return and /result
topics: /return, /result
section: Commands
order: 100
---
# /return and /result

End the running macro and give it a value, so the macro can be used like a function in an expression: `$[double(4)]`. `/result` also
prints the value when the macro was called as a command.

## Usage

```
/return [expression]
/result [expression]
```

## Examples

`/result` serves both ways of calling a macro:

```
/def double = /result {1} * 2
/double 21
/eval /echo four doubled is $[double(4)]
```

```
42
four doubled is 8
```

`/return` never prints:

```
/def half = /return {1} / 2
/half 10
/eval /echo half of 10 is $[half(10)]
```

```
half of 10 is 5
```

Returning early, from inside an `/if`:

```
/def pick = /if ({1} > 5) /return "big"%; /endif%; /return "small"
/eval /echo $[pick(9)] $[pick(1)]
```

```
big small
```

## Details

* The argument is an **expression**, not text: write `/return "small"` with quotes, `/return {1} * 2`, or `/return hp` for a variable's
  value. Parameters are `{1}`, `{*}`, as in any expression.
* Both stop the macro at once; commands after them do not run. Inside a loop they leave the loop and the macro.
* With no expression the value is 0.
* A macro that ends without `/return` has the value of the last command it ran.
* Inside `/eval` text, `/return` ends only the `/eval`, not the macro around it.
* The value is also left in `%?` for the next command.
* The value of a special on/off variable is its name, such as `on`; write `/return +borg` to return the number 1 or 0 instead.
* `/result` prints only when the macro was called as a command (`/double 21`); called as a function (`$[double(4)]`) it is as silent as
  `/return`.
* Division of whole numbers gives a whole number: `/return 9 / 2` gives 4. Use `9.0 / 2` for 4.5.

## Compatibility

TinyFugue-compatible.

## See also

[[/test]], [[/expr]], [[Expressions]], [[Macros]], [[/exit]], [[/break]]
