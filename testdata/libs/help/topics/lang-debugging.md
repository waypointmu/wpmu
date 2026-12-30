---
title: Debugging scripts
topics: debug, debugger, debugging
section: Scripting language
order: 270
---
# Debugging scripts

The Developer Tools can stop a macro at a breakpoint and step through it ([[/devtools]]). Besides that there are good tools for
finding out why a script does what it does: the error messages, test commands that run a trigger or hook without a game, listings of what is defined, an echo of every trigger as it
fires, and safety limits that stop a runaway script. This page shows how to use them together.

## Read the error message

Every error and warning starts with `%` and says where it came from:

```
% bad: condition syntax error: expected operator or ')', found 'hi'.
% usesP: nofunc: no such function
% ms.tf, line 12: hp: Warning: possibly missing '%;' or ')' before /echo
```

* The name before the colon is the innermost macro or command that was running (`bad`, `usesP`, or a command name in capitals such as
  `DEF`). An unnamed macro shows as `#` and its number.
* While a file is loading, the file name and line number come first.
* `Warning:` marks something that ran anyway but looks wrong.

A macro body is checked as a whole before it runs: an `/if` without `/endif`, or a `/done` with no loop, stops the whole body with one
message, so a half-broken macro does not run halfway.

## Catch an error

`/try ... /catch e ... /endtry` gives the error as a value with its `message`, `kind`, `file` and `line` ([[/try]]).
`/whence name` says where a macro was defined, `/script list` shows the loaded files, and `/profile` shows where time goes.

## Test triggers and hooks without a game

`/trigger text` pretends `text` came from the game; `/trigger -n text` only says which macros would run, and why the others would not:

```
/trigger -n Bob tells you: hi
```

```
% All of the following macros would be applied:
% F         10 logtell
% One of the following macros would also be applied:
%            5 bobtell
% The following matching macros would not be applied:
%            1 anytell
% Text would have triggered 2 macros.
```

`/trigger -hEVENT args` does the same for a hook, such as `/trigger -n -hCONNECT mygame`. If nothing is listed, the pattern does not match:
check it with `/echo $["text" =/ "pattern"]` for a glob or `/echo $[regmatch("pattern", "text")]` for a regexp. See [[/trigger]],
[[Patterns]] and [[Priority and fall-through]].

## Watch triggers fire

Set `%mecho` to see each trigger and hook as it runs:

| Value | Shows |
|---|---|
| `off` | nothing (the default) |
| `on` | every trigger and hook, except those defined with `-i` |
| `all` | every trigger and hook, including `-i` ones |

```
/set mecho=on
/def -t'echoed*' e1 = /echo body
/trigger echoed line
```

```
+TRIGGER: /e1 echoed line
body
```

Each line starts with `%mprefix` (`+`), repeated once for each level of nesting, so you can see which macro started which.

## Look at what is defined

| Command | Shows |
|---|---|
| `/list name` | the full definition of a macro, as you would type it |
| `/list -s pattern` | the number and name of each macro whose name matches |
| `/list` with `-t`, `-h`, `-b` and its other options | macros chosen by their trigger, hook, key or other fields |
| `/listvar pattern` | variables and their values (`-s` for names only) |
| `/listdef`, `/listtrig`, `/listhook`, `/listbind` | definitions of one kind |
| `$[ismacro("name")]` | 0 if there is no such macro, otherwise its number |

A trigger that "does nothing" has often been defined twice: the newer definition replaced the older, or a copy with the same priority is
winning the random pick. `/list -s` shows you every one. See [[/list]] and [[/listdef and the other lists]].

## Print what you have

`/echo` is the everyday tool. Bracket values so that empty strings and stray spaces show:

```
/def t1 = /echo [%{1}] [%{2-none}] [%#]
/t1 "a b" c
```

```
["a] [b"] [3]
```

This one shows a common surprise: arguments are split on spaces, and quotes do not group words. In an expression, `$[...]` prints the
result: `/echo $[strlen(name)]`.

## Safety limits

A script that loops forever or calls itself endlessly is stopped with a message, and you keep control of the client:

| Variable | Stops | Default |
|---|---|---|
| `%max_recur` | macros calling macros deeper than this | 100 |
| `%max_instr` | one command running more statements than this | 1000000 |
| `%max_trig` | more triggers than this in about ten seconds (turns `%borg` off) | 1000 |
| `%max_hook` | more hooks than this in about ten seconds (turns `%hook` off) | 1000 |

```
/def loop = /loop
/loop
```

```
% loop: recursion count exceeded %max_recur (100)
```

If `%max_trig` turned `%borg` off, triggers stay off until you `/set borg=on`.

## Extra warnings

`/set pedantic=on` adds warnings for code that is legal but often a mistake, such as `=` (assignment) where `==` (comparison) was
probably meant:

```
/set pedantic=on
/def pp = /test x = 1
/pp
```

```
% pp: suggestion: use == instead of =
```

Other warnings can be turned off one by one: `%warn_curly_re` (braces in regexps), `%warn_def_B` (the old `/def -B`) and `%warn_status`
(status line changes).

## A checklist for a trigger that does not fire

1. `/trigger -n` with the exact line from the game. Copy it from the screen, including punctuation.
2. Glob patterns must match the whole line; regexps with a capital letter are case-sensitive.
3. Is the line a prompt? Prompts fire the `PROMPT` hook, not triggers (see [[Prompts]]).
4. Is `%borg` on? Is a `-E` condition false, or a `-w` world different?
5. Does a higher-priority trigger without `-F` also match?
6. `/set mecho=on` and watch.

## Lua and JavaScript

Lua and JavaScript scripts have their own error reports and tools; see [[Lua scripting]] and [[JavaScript scripting]]. When a problem
might be in the client rather than your script, see [[Troubleshooting]] and [[Reporting a problem]].

## Compatibility

The error messages, `/trigger -n`, `/list` and the limits are TinyFugue-compatible; `/try`, `/profile` and the debugger are additions. `%mecho` echoes triggers and hooks; TinyFugue also
echoes macros called by name, which WaypointMU does not.

## See also

[[/trigger]], [[/list]], [[/listvar]], [[Special variables]], [[Triggers]], [[Hooks]], [[Tips and style]]
