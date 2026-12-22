---
title: Lines, commands and statements
topics: syntax, statements, statement, %;, separator
section: Scripting language
order: 20
---
# Lines, commands and statements

Everything the scripting language runs starts as a line of text: a line you type, a line of a script file, or a macro body. This
page explains how the client decides what a line is, how one line can hold several commands, and how script files are read.

## Commands and plain text

A line that starts with `/` is a **command**. Any other line is **plain text**, and it is sent to the current world as it is.

```
/echo This is a command: it prints this line on your screen.
say This line is plain text: the game receives it.
```

The word after the `/` names the command. It is looked up like this:

| You write | What runs |
|---|---|
| `/name args` | your macro called `name` if there is one, otherwise the built-in command `name` |
| `/@name args` | always the built-in command `name`, even when a macro has the same name |
| `/!name args` | `/name`, with its return value turned round: true becomes 0, false becomes 1 |
| `/#123 args` | the macro numbered 123 (the number `/list` shows) |
| `//text` | not a command: `/text` is sent to the world, with one `/` taken off |

Command names are not case-sensitive: `/ECHO hi` and `/echo hi` are the same. If the name is neither a macro nor a built-in command,
the client says so (`% nosuchcmd: no such command or macro`) and the `NOMACRO` hook runs ([[Hooks]]).

A macro with the name of a built-in command replaces it everywhere, which is how the library extends some commands. The client warns
when you do it by accident:

```
/def version = /echo my own version
% DEF: warning: macro "version" conflicts with the builtin command.
/version
my own version
```

`/@version` still runs the built-in command, which prints the client's version. A few everyday commands, `/echo` among them, are themselves macros
from the library that call a built-in such as `/_echo`; for those, `/@echo` only answers `% echo: not a builtin command`.

Plain text sent with no world connected prints `% Not connected.`

## Statements: several commands in one

Inside a macro body, `%;` separates **statements**. Each statement is a command or a line of plain text, and they run one after
another:

```
/def hello = /echo one%; /echo two%; wave
/hello
one
two
```

and then `wave` is sent to the game (or, with no world connected, `% Not connected.` is printed). Spaces after `%;` do not matter. A literal `%;` is written `%%;`. `%|` also separates two
statements but connects them as a pipe: what the first one prints becomes input the second can read ([[Files and streams]]).

`/if ... /endif` and `/while ... /done` are **compound statements**: their parts are statements of their own, separated by `%;`, and
the whole block counts as one statement of the body.

```
/def counter = /let i=0%; /while (i < 3) /echo i=%i%; /test ++i%; /done
/counter
i=0
i=1
i=2
```

See [[/if]], [[/while]] and [[/for]].

## Typed lines and script lines are not substituted

There are two kinds of place that run commands, and they treat text differently:

* A **macro body** (and the text given to `/eval`, `/repeat` and `$(...)`) is substituted every time it runs: `%name`, `%1`,
  `$[...]` and the other forms are replaced, and `%;` splits it into statements. See [[Substitution]].
* A **top-level line**, one you type or one read from a script by `/load`, is run as it is: `%x` stays `%x`, `$[1+1]` stays
  `$[1+1]`, and `%;` does not split it. Only a line that begins with `/if` or `/while` is split at `%;`, so that a whole
  conditional or loop can be written on one line.

So `/set a=1%; /set b=2` typed at the prompt sets `a` to the text `1%; /set b=2`. Write one command per line, or put the commands in
a macro. To run a single line with substitution, give it to `/eval`:

```
/set x=5
/eval /echo x is %x, x+1 is $[x+1]
x is 5, x+1 is 6
```

The special variable `sub` changes the rule for typed lines: with `/set sub=full`, what you type is substituted like a macro body
([[Special variables]]). Lines of script files are never substituted.

## Script files

A script file is read one line at a time, and each line runs as a top-level line:

* Every line must be a command: after any leading blanks, it starts with `/`. A line of plain text stops the load with
  `Invalid command. Aborting.`
* A line whose first character is `;` or `#` is a **comment** and is skipped. Blank lines are skipped too.
* A line ending in `\` **continues** on the next line: the backslash is removed and the next line, without its leading blanks, is
  joined on. A line ending in `%\` is not continued (the `%` keeps the backslash).
* Blanks after a final `\` produce a warning, and so does an indented line that follows a finished command, because a `\` is
  probably missing.

```
; greet.tf: a small example
/def greet = \
    /echo Hello, %{1-world}!%; \
    /echo Nice to see you.
```

The three lines of `/def` are one command. When it runs, `/greet Ana` prints `Hello, Ana!` and `Nice to see you.`

`/load` and `/require` read script files: [[/load and related]]. `/exit` stops reading the current file early ([[/exit]]).

## Return values

Every command and statement has a **return value**, which `%?` holds until the next command runs. Built-in commands return a true
(non-zero) value when they succeed and 0 when they fail; plain text returns 1 when it was sent and 0 when it could not be. A list of
statements returns the value of the last one that ran.

```
/!false
/echo %?
1
```

[[How a macro body runs]] covers return values in macros.

## Compatibility

TinyFugue-compatible: commands, `%;`, `%|`, the `/@`, `/!` and `/#` forms and the script file rules behave as in TinyFugue.

## See also

[[The scripting language]] · [[How a macro body runs]] · [[Substitution]] · [[Macros]] · [[/load and related]] · [[/eval]]
