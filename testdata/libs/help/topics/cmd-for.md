---
title: /for
topics: /for
section: Commands
order: 100
---
# /for

Counts a variable from one number to another and runs commands once for each value. A shorter way to write the most common `/while`
loop.

## Usage

```
/for variable start end commands
```

`variable` is a name (without `%`). `start` and `end` are numbers or expressions; the count goes up by one and includes `end`. The rest
of the line is the commands to run.

## Examples

Typed at the prompt:

```
/for i 1 3 /echo room %i
```

```
room 1
room 2
room 3
```

Inside a macro, the commands are expanded once when the macro runs and again on each pass of the loop, so anything meant for the loop
is doubled: `%%i`, `$$[...]`, `%%;`:

```
/def squares = /for i 1 %1 /echo $$[i * i]
/squares 3
/def twice = /for i 1 2 /echo a %%; /echo b
/twice
```

```
1
4
9
a
b
a
b
```

## Details

* If `end` is smaller than `start`, the commands do not run at all.
* The variable is a local variable of the loop; commands in the loop can read it, and so can macros they call. It is gone when the loop
  ends.
* The commands are run as a macro body, so `%` and `$[...]` in them are substituted on every pass, even when you type `/for` at the
  prompt with substitution off.
* Use `/break` to leave the loop early.
* For anything other than counting by one, write a `/while` loop.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[/while]], [[/break]], [[/let]], [[How a macro body runs]]
