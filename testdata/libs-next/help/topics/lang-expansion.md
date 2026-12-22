---
title: How a macro body runs
topics: body, macro body, expansion, evaluation, execution, reentrance
section: Scripting language
order: 40
---
# How a macro body runs

A macro body is stored exactly as you wrote it. Each time the macro runs, the body is cut into statements and each statement is
substituted and then run. Knowing the order of those steps explains almost every surprise a script can give you: why `%%` is needed
in nested definitions, why a variable set early in a body is seen later in it, and what a macro returns.

## The steps

When a macro is called, the client:

1. **Checks the depth.** A macro that calls macros that call macros may go only `%max_recur` levels deep (100 by default).
2. **Opens a new scope** for the run: its own positional parameters (`%1`, `%*`...) and room for local variables made with `/let`
   ([[Variables]]).
3. **Splits the body into statements** at each `%;`. `/if ... /endif` and `/while ... /done` blocks are kept together as one
   statement ([[Lines, commands and statements]]).
4. **Runs the statements in order.** Just before a statement runs, it is substituted: `%name`, `%1`, `$[...]`, `$(...)`, `%%` and
   the other forms are replaced, from left to right, in one pass ([[Substitution]]).
5. **Runs the substituted statement.** If it began with `/`, it is a command; otherwise it is text and is sent to the game.
6. **Returns** a value, and closes the scope.

Because each statement is substituted only when its turn comes, a statement sees what the statements before it did:

```
/def t1 = /set a=1%; /echo a is %a%; /set a=2%; /echo now %a
/t1
a is 1
now 2
```

The same holds inside `/if` and `/while`: the parts of a block are substituted when they run, so the body of a loop is substituted
again on every pass.

## What substitution can and cannot do

Substitution produces text once; that text is not substituted again. A variable whose value contains `%x` puts `%x` into the
statement, and nothing expands it unless the statement itself substitutes (as `/eval` does).

Whether a statement is a command is decided from how it is written, before substitution. A statement written with a leading `/`
stays a command, whatever its name expands to, and one written without it stays text, even if it expands into something that starts
with `/`:

```
/def run = /%{*}
/run echo hi from run
hi from run
/def fwd = %{*}
/fwd /echo sent, not run
```

`/run` built the command `/echo hi from run` and ran it. `/fwd` sent the text `/echo sent, not run` to the game instead (with no world
connected you see `% fwd: Not connected.`). To run text you built as a command, give it to `/eval`.

A malformed substitution stops the whole macro, not just the statement:

```
/def bad = /echo before%; /echo %{ 1}%; /echo after
/bad
before
% bad: unmatched { or illegal character ' '
```

## Return values

Every run of a macro ends with a value, which the caller sees in `%?` or, when it called the macro as a function, as the value of the
call:

* `/return value` ends the macro at once with that value. A bare `/return` returns `0`.
* `/result value` does the same, and when the macro was run as a command it also prints the value.
* Without either, the macro returns the value of the last statement it ran.

```
/def a = /echo one%; /return 5%; /echo never printed
/a
one
/echo a returned %?
a returned 5
/def noret = /echo working
/noret
working
/echo noret returned [%?]
noret returned [1]
```

`/echo` returned 1, so `noret` did too. The value is separate from what the macro prints: `$(...)` captures what a macro prints, and
a function call gives what it returns ([[Substitution]], [[Expressions]]).

## Leaving early

* `/return` and `/result` leave the macro ([[/return and /result]]).
* `/break` leaves the innermost `/while` or `/for` loop, or several with `/break n` ([[/break]]).
* `/exit` stops every macro that is running and also stops the script file being loaded, if any ([[/exit]]).

## Macros that define macros

When a body contains a `/def`, the inner definition is part of a statement of the outer body, so it is substituted when the outer
macro runs, before the inner macro exists. Anything meant for the inner macro has to survive that first pass: write `%%` for each
`%` and `$$` for each `$` that the inner macro should see. Work from the inside out: decide what the inner macro should look like,
then double what must wait.

```
/def follow = /def -t"%{1} goes *" do_follow = go %%3
/follow Joe
/list do_follow
% 762: /def -p1 -mglob -t'Joe goes *' do_follow = go %3
```

`%{1}` was replaced by `Joe` when `/follow` ran; `%%3` became `%3`, which the trigger will fill with the third word of the line
that sets it off. A `%;` that belongs to the inner body is written `%%;`; a plain `%;` would end the outer `/def` statement instead.

The same rule makes `/for` and `/repeat` need doubling: their command is substituted when you call them and again each time it runs.

```
/def countdown = /for i 0 %{1} /echo $$[%{1} - i]
/countdown 2
2
1
0
```

With a single `$` the expression would be worked out once, before the loop, and every line would be the same.

## Running text as a body: /eval

`/eval text` runs `text` as if it were a macro body: it is split at `%;` and fully substituted, with the caller's positional
parameters. It is the way to run a command you have built, or to substitute twice on purpose:

```
/def showvar = /eval /echo %{1} is %%{%{1}}
/set colour=teal
/showvar colour
colour is teal
```

`/eval -s0` runs the text with no substitution at all. Use it for text that came from the game: never run such text with
substitution, or a game could make your client run commands. See [[/eval]].

## Reentrance: a macro running more than once

A macro can be running several times at once: when it calls itself, or when something it does sets off a trigger or hook that calls
it again. Each run has its own positional parameters and its own `/let` variables; global variables are shared by all of them.

```
/def down = /if ({1} > 0) /echo %1%; /down $[{1} - 1]%; /endif
/down 3
3
2
1
```

Two limits stop scripts that never end, without stopping the client:

* `%max_recur` (100) limits how deep calls may nest: `% forever: recursion count exceeded %max_recur (100)`.
* `%max_instr` (1000000) limits how many statements one line you type, or one event, may run in all; a loop that never ends is
  stopped with `% spin: instruction count exceeded %max_instr (1000000).`

You can lower either limit with `/set`. The client keeps a ceiling for each (by default the values above) that a script cannot raise
them past, and a value of 0 means the ceiling.

## Watching it happen

`/set mecho=on` prints a line each time a trigger or hook runs a macro, and [[Debugging scripts]] has more ways to see what a body
does.

## Compatibility

TinyFugue-compatible: statements are substituted one at a time as they run, and the return values, limits and messages are
TinyFugue's.

## See also

[[Macros]] · [[Substitution]] · [[Lines, commands and statements]] · [[Variables]] · [[/eval]] · [[Debugging scripts]]
