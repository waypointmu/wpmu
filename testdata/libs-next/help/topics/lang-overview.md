---
title: The scripting language
topics: scripting, scripting language, tf scripting, tinyfugue language, language
section: Scripting language
order: 10
---
# The scripting language

Both WaypointMU clients, wpmu and the WaypointMU Client, understand the same command language: WaypointMU's TinyFugue-compatible
scripting language. Everything you type that starts with `/` is a command in it, and a script is simply a file of those commands. If
you have macros, triggers or whole `.tf` files written for TinyFugue, they run here as they are; the few places where WaypointMU
behaves differently are listed in [[TinyFugue compatibility]].

The clients also run Lua and JavaScript, which suit larger programs: see [[Lua scripting]] and [[JavaScript scripting]]. This section
is about the TinyFugue-compatible language.

## What the language is for

The language sits between you and the game. It sees every line the game sends and every line you type, and lets you react to both.

| You want to | Use | Read |
|---|---|---|
| make a command of your own | a macro: `/def name = body` | [[Macros]], [[/def]] |
| react to text from the game | a trigger: `/def -t'pattern' name = body` | [[Triggers]], [[Patterns]] |
| react to events (connecting, disconnecting...) | a hook: `/def -hCONNECT name = body` | [[Hooks]] |
| remember something | a variable: `/set name=value`, read as `%name` | [[Variables]] |
| calculate or compare | an expression: `$[hp * 2]`, `/test`, `/if (...)` | [[Expressions]] |
| decide and repeat | `/if`, `/while`, `/for` | [[/if]], [[/while]], [[/for]] |
| change how text looks | `/hilite`, `/gag`, attributes | [[Display attributes and colours]] |
| do something later, or again and again | `/repeat`, `/at`, `/tick` | [[Timers and processes]] |
| send text to the game | plain text, `/send`, `/quote` | [[/send]], [[/quote]] |
| bind keys | `/bind`, `/dokey` | [[Key bindings in scripts]] |
| read and write files | `/load`, `tfopen()` | [[Files and streams]] |

## A first script

Save these lines in a file called `hello.tf`:

```
/def greet = /echo Hello, %{1-world}!
/def -t'* tells you *' tellnote = /echo -aB Tell from %1
/set score=5
/def addone = /set score=$[score + 1]%; /echo score is now %score
```

Load it with `/load hello.tf`, then try it:

```
/greet
Hello, world!
/greet Rick
Hello, Rick!
/addone
score is now 6
```

When a line such as `Ana tells you hello` arrives from the game, the trigger prints `Tell from Ana` in bold. `/list` shows the
macros you have, `/undef greet` removes one, and `/save myfile.tf` writes your macros to a file you can `/load` later.

## The ideas behind it

Four ideas carry most of the language:

* **Lines.** A line that starts with `/` is a command; any other line is text for the game. [[Lines, commands and statements]]
  explains this, script files, and how one line can hold several commands.
* **Macros.** A macro is a named body of commands. Calling it by name, a trigger, a hook, a key binding or a function call in an
  expression all run a macro: [[Macros]] and [[How a macro body runs]].
* **Substitution.** Before a macro body runs, `%name`, `%1`, `$[expression]` and the other special forms in it are replaced with
  their values: [[Substitution]].
* **Everything is text.** Variables hold text, and expressions turn text into numbers when they need to: [[Expressions]] and
  [[Variables]].

## The reference, in reading order

* [[Lines, commands and statements]]: commands, plain text, `%;`, script files, comments and continued lines.
* [[Command options]]: how `-x` options are written, for every command.
* [[Macros]]: defining, calling, listing and removing macros.
* [[How a macro body runs]]: the order in which a body is expanded and run, return values, nesting.
* [[Substitution]]: every `%` and `$` form.
* [[Expressions]]: values, types, operators and function calls.
* [[Variables]]: global and local variables, scope, the environment.
* [[Special variables]]: the variables that change how the client behaves.
* [[Triggers]], [[Patterns]] and [[Priority and fall-through]]: reacting to the game.
* [[Hooks]]: reacting to events.
* [[Display attributes and colours]], [[The status line]], [[Screen, paging and scrolling]] and [[History]].
* [[Key bindings in scripts]], [[Timers and processes]], [[Files and streams]] and [[Option parsing with getopts()]].
* [[Characters and encodings]], [[Telnet and game protocols]], [[Prompts]], [[Signals]] and [[Mail checking]].
* [[Debugging scripts]] and [[Tips and style]].

[[Command reference]] lists every command, and [[Functions]] every function you can call in an expression, with a page for each
group: [[String functions]], [[Math functions]], [[Time functions]] and the rest.

## Script files

A script is a text file of commands, one per line. `/load file` runs it, and `/require file` runs a file only if it has not been
loaded yet. A long command can be continued on the next line with a `\` at the end, and a line that starts with `;` or `#` is a
comment. The rules are on [[Lines, commands and statements]] and [[/load and related]].

Your startup file is a script the client runs for you when it starts: see [[Startup files]].

## The library

Many everyday commands are not built in but come from the TinyFugue library (tf-lib). Its main file is loaded when a client starts
and gives you commands such as `/addtiny`, `/retry` and `/nth`; other files add more when you ask for them, for example
`/require alias.tf` for `/alias`, or `/require tick.tf` for `/tick`. The library is downloaded the first time a client runs
([[Libraries]]). [[The TinyFugue library]] describes it, with a page for each optional file, such as [[Text utilities]],
[[List utilities]] and [[Aliases]].

## Finding out what is defined

* `/list` shows your macros and triggers, `/listvar` your variables, `/listbind` your key bindings and `/listworlds` your worlds.
* `/help name` opens the page for a command (`/help def`), a function (`/help strlen`) or a topic (`/help expressions`).
* [[Debugging scripts]] shows how to watch macros and triggers as they run.

## Compatibility

The language is TinyFugue-compatible: commands, functions, variables, hooks and the library behave as TinyFugue 5's do, with a short
list of deliberate differences (for example, whole numbers are 64-bit, so `$[2147483647 + 1]` is `2147483648`). [[TinyFugue compatibility]]
has the details. Commands that need Python or TinyFugue's own Lua module are not supported: [[Commands that are not supported]].

## See also

[[Welcome to WaypointMU]] · [[Command reference]] · [[Functions]] · [[The TinyFugue library]] · [[Lua scripting]] ·
[[JavaScript scripting]]
