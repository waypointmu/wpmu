---
title: /while
topics: /while, /do, /done
section: Commands
order: 100
---
# /while

Repeats commands as long as a condition stays true. `/done` closes the loop.

## Usage

```
/while (expression) commands /done
/while command%; /do commands /done
```

* In the first form the expression is tested before every pass; the loop runs while it is non-zero.
* In the second form a command is run before every pass and its return value is tested; `/do` starts the commands to repeat.
* The commands end with `%;` before `/done`.

## Examples

Count down with a local variable:

```
/def countdown = \
  /let n=%1%; \
  /while (n > 0) /echo %n...%; /test --n%; /done%; \
  /echo liftoff!
/countdown 3
```

```
3...
2...
1...
liftoff!
```

Walk through a macro's arguments with `/shift`:

```
/def each = /while ({#}) /echo item: %1%; /shift%; /done
/each sword shield helm
```

```
item: sword
item: shield
item: helm
```

A command as the condition:

```
/set tries=0
/def again = /test ++tries%; /return tries < 3
/def attempt = /while /again%; /do /echo try %tries%; /done
/attempt
```

```
try 1
try 2
```

## Details

* `/break` leaves the loop early; `/break 2` leaves two nested loops. See [[/break]].
* The condition sees parameters as `{1}`, `{#}` and variables by name, as in [[/if]].
* Variables made with `/let` inside the loop belong to the macro, so they keep their values from one pass to the next.
* `/while` can be typed at the prompt; its `%;` separators work there even when substitution is off. But `%n` in the commands is only
  replaced in a macro or with substitution on, so loops are best kept in macros.
* **Runaway loops.** A macro that runs more than `%max_instr` commands (one million by default) is stopped with
  `% name: instruction count exceeded %max_instr (1000000).` The client carries on.
* `/do` and `/done` are only meaningful as part of a `/while`.

## Compatibility

TinyFugue-compatible. Runaway loops are stopped by `%max_instr`; a `%max_iter` variable, if you set one, has no effect.

## See also

[[/for]], [[/break]], [[/if]], [[/shift]], [[/let]], [[Expressions]]
