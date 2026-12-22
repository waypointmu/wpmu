---
title: /def
topics: /def, define
section: Commands
order: 100
---
# /def

Defines a macro: a named command of your own, a trigger that reacts to a line from the game, a hook that reacts to something the client
does, a key binding, or any mix of these. Almost everything a script does starts with `/def`.

## Usage

```
/def [options] [name] [= body]
```

The name is optional for triggers, hooks and key bindings. The body is the text after `=`; it runs when the macro is called or fires.
In a definition typed on one line, separate commands with `%;`.

## Options

| Option | Meaning |
|---|---|
| `-t'pattern'` | trigger: run when a line from the game matches the pattern |
| `-mstyle` | pattern style for `-t`, `-h` and `-T`: `simple`, `glob`, `regexp` or `substr` (default: the `%matching` variable, normally `glob`) |
| `-h'EVENT [pattern]'` | hook: run when the client event happens; `A\|B` names several events, and the optional pattern must match the event's arguments |
| `-b'keys'` | key binding: run when the key sequence is typed (`^X` is Ctrl-X, `^[` is Escape) |
| `-B'name'` | old-style binding by key name; it warns that it is deprecated |
| `-ppriority` | priority among triggers or hooks that match the same thing (default 1) |
| `-F` | fall-through: lower-priority matches may run as well |
| `-cpercent` | chance, 0 to 100, that a match runs the body (default 100) |
| `-ncount` | delete the macro after it has fired `count` times as a trigger or hook (default 0: never) |
| `-1` | the same as `-n1`: fire once |
| `-E'expression'` | only consider the macro while the expression is true |
| `-wworld` | only match lines and events of that world; `-w` alone means the current world |
| `-T'type'` | only match worlds whose type matches the pattern |
| `-aattrs` | display attributes for the matched line: `-ag` gags it, `-ah` hilites it, `-aBCred` makes it bold red; `-f` is an old spelling |
| `-P'part attrs'` | attributes for part of a regexp match: `-P1Cred`, several joined with `;` (`-P1Cred;2u`) |
| `-A'attrs'` | only match a line that already has exactly these attributes |
| `-i` | invisible: left out of `/list`, `/save` and `/purge` unless they are given `-i` |
| `-q` | quiet: running it does not count as handling the line or event |

Numbers given to `-p`, `-c` and `-n` may be expressions or variable names; they are read once, when the macro is defined. A negative
number counts as "not given" and gets the default. The quotes around an option's text are only needed when it contains spaces.

## Examples

A command of your own. `%1` is the first word of the arguments and `%{-1}` everything after it:

```
/def greet = /echo Hello, %1! You brought %{-1}.
/greet Ann a pie and a map
```

```
Hello, Ann! You brought a pie and a map.
```

A trigger, tested with `/trigger` instead of a real game line. The words of the line become `%1`, `%2` and so on:

```
/def -t'* has arrived.' arrive = /echo -- >> %1 is here
/trigger Gandalf has arrived.
```

```
>> Gandalf is here
```

A regexp trigger that picks pieces out of the line with groups, read back as `%P1`, `%P2`:

```
/def -mregexp -t'^(\w+) gives you (\d+) gold' gold = \
  /echo +%P2 from %P1
/trigger Bilbo gives you 12 gold coins.
```

```
+12 from Bilbo
```

A hook; for `CONNECT`, `%1` is the world's name:

```
/def -h'CONNECT' onconn = /echo connected to %1
```

Priority and fall-through. Only the highest-priority match runs, unless it is marked `-F`:

```
/def -t'Pong' -p5 hi = /echo high
/def -t'Pong' -p1 lo = /echo low
/trigger Pong
/def -t'Ping' -p5 -F fa = /echo first
/def -t'Ping' -p1 fb = /echo second
/trigger Ping
```

```
high
first
second
```

A one-shot trigger, and one that only works while a variable is set:

```
/def -1 -t'The gate opens.' gate = /echo through!
/set fighting=0
/def -E'fighting' -t'You are hit*' flee = /echo flee!
```

The first fires once and then deletes itself; the second does nothing until `/set fighting=1`.

Triggers with no body that only change how a line looks:

```
/def -ag -t'*advertisement*'
/def -aBCred -t'*attacks you*' danger
/def -mregexp -P1BCyellow -t'(\d+) gold' goldhl
```

The first hides the line, the second shows it bold red, the third colours only the number.

A key binding (Escape, then `z`):

```
/def -b'^[z' = /echo you pressed Esc-z
```

## Details

* **Return value.** `/def` returns the new macro's number, or 0 if it failed. `/list` shows the numbers.
* **Names** are case-insensitive: `/def Hello` and `/hello` are the same macro. A name may not contain spaces or start with `#`, `@`,
  `!` or `/`, and the language's keywords (`if`, `while`, `let`, `set`, `test` and the like) are refused.
* **Redefining.** Defining a name that already exists replaces the old macro and prints `% DEF: Redefined macro name`; an identical
  redefinition changes nothing. With `%redef` off, redefinition is refused instead (see [[Setting shortcuts]]).
* **Builtin names.** A macro may share a name with a builtin command. You are warned, and your macro wins; `/@name` still runs the
  builtin.
* **When the body is expanded.** `%` and `$[...]` in the body are substituted each time the macro runs, not when it is defined. When a
  macro defines another macro, double them (`%%1`, `$$[...]`) so they survive the first expansion. See [[How a macro body runs]].
* **Several matches.** Among the non-fall-through matches of the winning priority, one is chosen at random; fall-through ones all run.
  See [[Priority and fall-through]].
* **Counting fires.** `-n` and `-1` count only trigger and hook fires; calling the macro by name does not use them up.
* **Quiet.** A `-q` macro still runs, but `/trigger` does not count it, and a `SEND` or `PROMPT` hook defined with `-q` does not stop the
  line being sent or shown.
* **Partial attributes** (`-P`) need a regexp pattern. The part is a group number, or `0` for the whole match.
* **Worlds.** `-w` with an unknown world prints `% DEF -w: No world name` and defines nothing.
* `-E` is checked for every candidate line, so keep it cheap. An expression with a syntax error is refused when you define the macro.

## Compatibility

TinyFugue-compatible. The `substr` pattern style is a WaypointMU addition.

## See also

[[Macros]], [[Triggers]], [[Hooks]], [[Patterns]], [[Display attributes and colours]], [[/list]], [[/edit]], [[/undef and related]],
[[/trigger]], [[/bind and /unbind]], [[/trig and its shortcuts]]
