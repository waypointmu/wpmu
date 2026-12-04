---
title: Macros
topics: macros, macro
section: Scripting language
order: 30
---
# Macros

A macro is a named list of commands: your own command. You make one with `/def`, and from then on typing its name runs its body.
Triggers, hooks and key bindings are macros too, made with extra options, so everything you automate in the scripting language is
built from macros.

```
/def hello = /echo Hello, %{1-world}!
/hello
Hello, world!
/hello Ana
Hello, Ana!
```

## Defining a macro

```
/def [options] [name] [= body]
```

* **The name** is what you type after the `/` to run it. Use letters, digits and `_`, starting with a letter. A name may not contain
  blanks or start with `#`, `@`, `!` or `/`, and the language's own words (`if`, `while`, `set`, `let`, `return`, `test` and the
  like) are reserved:

```
/def my macro = /echo no
% DEF: illegal macro name "my macro".
/def if = /echo no
% DEF: "if" is a reserved word.
```

* **Names are not case-sensitive.** `/HELLO` runs `hello`.
* **The body** is everything after the `=`. It can hold several commands separated by `%;`, and in a script file it can run over
  several lines ending in `\` ([[Lines, commands and statements]]). The body is stored as you wrote it and substituted afresh each
  time the macro runs ([[How a macro body runs]]).
* **A macro needs no body** when its options do all the work. This one gags every line that contains `spam`:

```
/def -ag -t'*spam*'
```

* **A macro needs no name** when nothing calls it by name, as with that trigger; a name is still handy for `/undef` and `/list`.

Spaces around the `=` do not matter in `/def`.

## Defining it again

Defining a name that already exists replaces the old macro, with a message:

```
/def hello = /echo Hi, %{1-there}.
% DEF: Redefined macro hello
```

Repeating exactly the same definition changes nothing and prints nothing, so a script can safely be loaded twice. With
`/set redef=off`, replacing is refused instead (`% DEF: macro hello already exists`).

A macro may have the name of a built-in command. It then runs instead of the built-in, and `/@name` still reaches the built-in;
see [[Lines, commands and statements]].

## Numbers

Every macro gets a number when it is defined. `/def` returns it, `/list` shows it, `/#number` runs the macro with that number and
`/undefn number` removes it. Numbers are given out in order and are not kept between sessions, so refer to macros by name in
scripts.

## The options

The options make a macro more than a command. The main ones, all described on [[/def]]:

| Option | Makes the macro |
|---|---|
| `-t'pattern'` | a trigger: it runs when a line from the game matches ([[Triggers]]) |
| `-h'EVENT'` | a hook: it runs when something happens, such as `CONNECT` ([[Hooks]]) |
| `-b'keys'` | a key binding: it runs when you press the keys ([[Key bindings in scripts]]) |
| `-m style` | match its pattern as `simple`, `glob`, `regexp` or `substr` text ([[Patterns]]) |
| `-p n`, `-F` | choose its priority, and let other matches run as well ([[Priority and fall-through]]) |
| `-a attrs`, `-P` | change how the matched line looks: gag, hilite, colour ([[Display attributes and colours]]) |
| `-n n`, `-1` | run only `n` times (or once), then remove itself |
| `-c n` | run only with a chance of `n` percent |
| `-E expr` | match only while the expression is true |
| `-w world`, `-T type` | match only for one world, or one type of world |
| `-i` | be invisible: `/list`, `/save` and `/purge` skip it unless you add `-i` |
| `-q` | be quiet: its runs are left out of the count of matches that `/trigger` returns |

Options are written as on every command: [[Command options]].

## Calling a macro

A macro runs when:

* you type its name as a command, `/hello Ana`, or another macro body does;
* its trigger matches a line from the game, its hook's event happens, or its keys are pressed;
* an expression calls it like a function, `hello("Ana")`;
* `/#number` names it, or a command such as `/repeat` or `/eval` runs a line that calls it.

What follows the name becomes its **arguments**: `%1` is the first word, `%2` the second, `%*` all of them and `%#` how many.
Called as a function, each argument is one parameter, however many words it holds. See [[Substitution]].

## Macros as functions

An expression can call any macro: the value of the call is the macro's return value, which you set with `/return` or `/result`.
`/result` also prints the value when the macro is run as a command, so one macro can serve both ways:

```
/def dbl = /return {1} * 2
/echo $[dbl(21)] $[dbl(dbl(2))]
42 8
/def area = /result {1} * {2}
/area 3 4
12
/echo $[area(3, 4) + 1]
13
```

A macro without `/return` or `/result` returns what its last command returned. Inside an expression its arguments are written
`{1}`, `{2}`, `{*}` without the `%` ([[Expressions]]). Macros can call themselves, up to the depth `%max_recur` allows (100 unless
you change it).

## Seeing and removing macros

| Command | Does |
|---|---|
| `/list [name]` | shows macros as `/def` commands; `-s` gives a short form, `-i` includes invisible ones ([[/list]]) |
| `/listdef`, `/listtrig`, `/listhook`, `/listbind` | the same for one kind of macro ([[/listdef and the other lists]]) |
| `/undef name` | removes a macro by name; `/undefn` by number, `/undeft` by trigger pattern ([[/undef and related]]) |
| `/purge [pattern]` | removes every macro whose name matches; with no pattern, every visible macro ([[/purge and related]]) |
| `/save file` | writes your macros to a script you can `/load` later ([[/save and related]]) |
| `/ismacro name` | tests whether a macro exists ([[/ismacro and /isvar]]) |
| `/edit` | changes some options of an existing macro ([[/edit]]) |

```
/def p1 = /echo p1
/def p2 = /echo p2
/purge p*
/p1
% p1: no such command or macro
```

The macros the library defines are invisible, so `/list` and `/purge` with no options leave them alone.

## Macros that define macros

A body that contains a `/def` defines the inner macro each time the outer one runs. Because the outer body is substituted first, write
`%%` (and `$$`) for anything the inner macro should substitute when it runs. [[How a macro body runs]] explains this with examples.

## Compatibility

TinyFugue-compatible: `/def`, its options, macro numbers, redefinition and the reserved names behave as in TinyFugue.

## See also

[[/def]] · [[How a macro body runs]] · [[Substitution]] · [[Triggers]] · [[Hooks]] · [[Option parsing with getopts()]]
