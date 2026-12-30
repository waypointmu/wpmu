---
title: Variables
topics: variables, variable, globals, global variables, local variables, environment, environment variables
section: Scripting language
order: 70
---
# Variables

A variable is a name with a value. You use variables to remember things between commands (your target, a counter, a setting), and
the client uses some of them as its own settings. A value is always text, though expressions read it as a number when they need to.

```
/set target=orc
/def k = kill %target
```

There are three kinds:

* **Global variables**, made with `/set`, last until you remove them or quit.
* **Local variables**, made with `/let` inside a macro, last only while that macro runs.
* **Special variables** are globals the client itself reads, such as `matching` or `sigfigs`: [[Special variables]].

## Global variables: /set

```
/set name=value
/set name value
```

Both forms set a global variable; the second takes everything after the name as the value. There must be **no blank before the `=`**:
`/set x = 5` sets `x` to `= 5`, with a warning. `/set name` alone shows the value, and `/unset name` removes the variable.

```
/set colour=red
/set size 10 big
/def show = /echo [%colour] [%size]
/show
[red] [10 big]
/unset colour
/show
[] [10 big]
```

* Names are made of letters, digits and `_`, and should start with a letter: `/set 9lives=x` gives
  `% SET: illegal variable name: 9lives`.
* **Names are case-sensitive**: `Colour` and `colour` are two variables. (Macro names are not.)
* Avoid names that are also substitution selectors, such as `L`, `R` or `P1`: `%L` would mean the last argument, not your variable.
  `/set` warns when you try.
* An unset variable reads as empty: `%nosuch` gives nothing, and `nosuch` in an expression is the empty string.

`/listvar` lists variables, and `/listvar pattern` only those whose names match a glob pattern ([[/listvar]]). `/isvar name` tests
whether one exists ([[/ismacro and /isvar]]). `/toggle name` switches a variable between on and off ([[/toggle]]).

## Local variables: /let

`/let name=value` makes a variable that belongs to the macro run in progress. It disappears when the macro finishes, and it hides any
global of the same name meanwhile.

```
/def cnt = /let n=0%; /while (n < {1}) /test ++n%; /done%; /echo n=%n
/cnt 4
n=4
/echo [%n]
[]
```

When a `/let` hides a global, the client warns, because it is often a mistake:

```
/set n=100
/def loc = /let n=5%; /test n := n + 1%; /echo local n=%n
/loc
local n=6
```

Before `local n=6`, `/loc` prints `% loc: Warning:  Local variable "n" overshadows global variable of same name.` The warning is the
default message of the `SHADOW` hook; [[Hooks]] shows how to replace or silence it.

Use `/let` inside macros. A `/let` typed at the prompt or written at the top of a script file belongs to no macro: it makes a variable
of the outermost scope that every macro then sees, that hides the global of the same name, and that `/listvar` does not show. Use
`/set` there instead.

## Assignments in expressions

An expression can also set a variable: `/test n := n + 1`, `$[count += 1]`. The assignment changes the **nearest** variable with that
name: the local one if the running macro (or one that called it) has it, otherwise the global. If there is none at all, it **makes a
global**. That is an easy way to leave stray globals behind:

```
/def leak = /test fresh := 7
/leak
/echo the global fresh is %fresh
the global fresh is 7
```

Create a local first with `/let` when you want one. Unlike `/set` and `/let`, which always store text, `:=` keeps the type of the
value, so a float stays a float ([[Expressions]]).

## Scope is dynamic

When a macro reads a variable, the client looks in that macro's own locals, then in the locals of the macro that called it, then its
caller's, and so on, and finally in the globals. So a macro sees the local variables of every macro that is waiting for it to
finish:

```
/def inner = /echo inner sees x=%x%; /let x=inner-local
/def outer = /let x=outer-local%; /inner%; /echo outer still has x=%x
/set x=global
/outer
inner sees x=outer-local
outer still has x=outer-local
/echo global x=%x
global x=global
```

(The shadow warnings are left out.) `inner` read `outer`'s `x`; its own `/let` made a second local that was gone when it finished.
What a name means depends on who called the macro, not on where it was written. That makes small helpers convenient, and it means a
helper that forgets to `/let` its own working variable may quietly use, or change, one of its caller's. Give locals distinctive names,
or pass values as arguments.

To fix a value at the moment a macro is defined, put it in with `%` substitution in the `/def` itself ([[How a macro body runs]]).

## Positional parameters are not variables

`%1`, `%*`, `%#`, `%?`, `%L`, `%R` and `%P1` look like variables but are not: they are filled in from the macro's arguments and the
last match, they cannot be set with `/set`, and inside an expression they are written `{1}`, `{*}` and so on. See [[Substitution]].

## The environment

Programs started from the client, such as `/sh` commands and `/quote !command`, get environment variables. `/setenv name=value` sets a
global variable and also exports it, so those programs see it; `/export name` exports a variable that already exists
([[/set and /unset]]).

```
/setenv EDITOR=vi
```

The clients do not copy the whole environment they were started with into variables. They set a few themselves when they start,
such as `HOME` (your home folder), `TERM`, `TFLIBDIR` (the standard library's folder) and `version`; [[client]] lists the ones your client sets.

## Saving variables

Variables are not kept between sessions. Set the ones you always want in your startup file ([[Startup files]]), or let a script write
them out with `/listvar` and `/log` or the file functions ([[Files and streams]]).

## Compatibility

TinyFugue-compatible: `/set`, `/let`, dynamic scope, the warnings and `/setenv` behave as in TinyFugue. One difference: TinyFugue
starts with every environment variable as a variable, and the WaypointMU clients set only their own few.

## See also

[[Special variables]] · [[Substitution]] · [[Expressions]] · [[/set and /unset]] · [[/let]] · [[/listvar]]
