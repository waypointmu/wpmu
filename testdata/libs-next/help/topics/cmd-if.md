---
title: /if
topics: /if, /then, /elseif, /else, /endif
section: Commands
order: 100
---
# /if

Runs commands only when a condition holds, with optional `/elseif` and `/else` branches. It is the language's main way of making
decisions.

## Usage

```
/if (expr) commands
  [/elseif (expr) commands]...
  [/else commands]
/endif

/if command%; /then commands
  [/elseif command%; /then commands]...
  [/else commands]
/endif
```

* In the first form the condition is an expression in parentheses. It is true when its value is a non-zero number; text that is not
  a number, such as `"yes"`, counts as 0, so compare text explicitly (`{1} =~ "yes"`).
* In the second form the condition is a command, and its return value is tested; `/then` starts the commands to run when it is true.
* Every list of commands ends with `%;` before the next `/elseif`, `/else` or `/endif`, and every `/if` needs its `/endif`.

## Examples

```
/def hpcheck = \
  /if ({1} < 50) /echo %1: low%; \
  /elseif ({1} < 80) /echo %1: fair%; \
  /else /echo %1: fine%; \
  /endif
/hpcheck 20
/hpcheck 60
/hpcheck 99
```

```
20: low
60: fair
99: fine
```

A command as the condition:

```
/def known = \
  /if /ismacro %1%; /then /echo %1 is a macro%; \
  /else /echo no macro called %1%; \
  /endif
/known hpcheck
/known nosuch
```

```
hpcheck is a macro
no macro called nosuch
```

Comparing text, and nesting:

```
/def answer = /if ({1} =~ "yes") /echo agreed%; /endif
/def size = \
  /if ({1} > 0) \
    /if ({1} > 10) /echo big%; /else /echo small%; /endif%; \
  /else /echo not positive%; \
  /endif
```

## Details

* **Parameters in the condition.** The expression is evaluated directly, so write macro parameters as `{1}`, `{*}` and `{#}`, and
  variables by name (`hp`, not `%hp`). `%1` also works but gives a warning. See [[Expressions]].
* **Text comparisons** use `=~` (equal), `!~` (not equal), `=/` (matches a glob) and `!/`; `==` compares numbers.
* **A command that sends text.** If the condition command is plain text, it is sent to the game, and the test is only whether it was
  sent. To react to what the game answers, use a trigger.
* `/if` can be typed directly at the prompt; the `%;` separators work there even when substitution is off.
* `/then`, `/elseif`, `/else` and `/endif` are only meaningful inside an `/if`.
* Do not rely on the value of the `/if` statement itself; use `/return` inside a branch to give a macro a definite value.
* Long statements are easiest to read in a script file, one branch per line, with `\` at the end of each line to continue it.

## Compatibility

TinyFugue-compatible.

## See also

[[/while]], [[/for]], [[/test]], [[Expressions]], [[Lines, commands and statements]], [[/return and /result]]
