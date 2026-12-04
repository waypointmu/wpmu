---
title: Matching and evaluation functions
topics: regmatch(), replace(), substitute(), eval(), echo(), test(), whatis(), send()
section: Functions
order: 50
---
# Matching and evaluation functions

These functions connect expressions to the rest of the language: matching text against a regular expression, replacing text,
running text as commands or as an expression, printing and sending from inside an expression, rewriting the line a trigger matched,
and finding out what type a value has.

## regmatch()

`regmatch(pattern, text)` matches `text` against the regular expression `pattern`. It returns 0 when there is no match. On a match
it returns the number of captured pieces, counting the whole match, and sets these substitutions for the rest of the macro:

| substitution | holds |
|---|---|
| `%{P0}` | the whole matched text |
| `%{P1}`, `%{P2}`, ... | the parenthesised groups, in order |
| `%{PL}` | the text left of the match |
| `%{PR}` | the text right of the match |

In an expression, write them as `{P1}` and so on. The pattern syntax is Perl-compatible: `\d`, `\w`, `(?i)` for any case,
non-greedy `+?` and the rest, as described in [[Patterns]]. Inside a quoted string a backslash must be doubled, so the pattern `\d+`
is written `"\\d+"`. A pattern matches anywhere in the text unless you anchor it with `^` or `$`. An invalid pattern prints an
error and returns 0.

```
/test regmatch("(\\w+) tells you: (.*)", "Bob tells you: hi there")
/echo who=%{P1} what=%{P2}
/test regmatch("(\\d+)/(\\d+) hp", "You have 30/120 hp.")
/echo $[{P1} * 100 / {P2}]% [%{PL}] [%{PR}]
/echo $[regmatch("(?i)^HELLO", "hello")] $[regmatch("HELLO", "hello")]
```

Output:

```
who=Bob what=hi there
25% [You have ] [.]
1 0
```

The `P` substitutions are set when `regmatch()` runs, so read them on a later command, not in the same command that calls it. After
a match that returned 0 they still hold the previous match. The count stops at the last group that took part in the match:
`regmatch("(a)(b)?", "a")` is 2.

## replace()

`replace(find, with, text)` returns `text` with every occurrence of `find` replaced by `with`. Note the order: the text comes last.
`find` is plain text, not a pattern. The [[/replace]] command does the same job as a command.

```
/echo $[replace("-", "+", "a-b-c")]
/echo $[replace("orc", "troll", "an orc, an orc")]
```

Output:

```
a+b+c
an troll, an troll
```

## substitute()

`substitute(text)` replaces the line the current trigger matched with `text`. The new line is what you see, what is logged and what
lower-priority triggers match. `substitute(text, attrs)` adds display attributes to the line, and `substitute(text, attrs, inline)`
with `inline` set to 1 or `on` reads `@{...}` markers in `text`. It returns 1, or 0 with the message "not called from trigger" when
no trigger is running. The [[/substitute]] command is the same with options.

```
/def -t'* tells you: *' short = \
    /test substitute(strcat({1}, "> ", {-3}))
```

With this trigger, `Bob tells you: hi there` is shown as `Bob> hi there`.

## eval()

`eval(text)` runs `text` as if it were a macro body: it substitutes `%` references once, splits it at `%;` and runs each command.
It returns the result of the last command. This lets a script build a command as text and run it. A line that does not start with
`/` is sent to the world, as typed text is.

```
/set name=Bob
/test eval("/echo hello %name")
/set cmd=/echo stored command
/test eval(cmd)
/def greet = /test eval(strcat("/echo Hello, ", {1}, "!"))
/greet Ann
```

Output:

```
hello Bob
stored command
Hello, Ann!
```

Never pass text that another player wrote to `eval()`: a line from the game could carry commands. The [[/eval]] command does the
same job and has an option to turn substitution off. TinyFugue's `eval()` takes a second argument for the substitution level;
WaypointMU accepts it and ignores it.

## test()

`test(text)` reads `text` as an expression and returns its value. Use it for a condition or formula held in a variable.

```
/set x=3
/set rule=x > 1 & x < 9
/echo $[test("x * 2")] $[test(rule)] [$[test("nosuchvar")]]
```

Output:

```
6 1 []
```

A name that is not a variable gives an empty value, not an error. The [[/test]] command is the usual way to call a function for its
effect alone.

## echo()

`echo(text)` prints `text` and returns 1. Unlike the `/echo` command it keeps leading and trailing spaces exactly. The optional
arguments are `echo(text, attrs, inline, destination)`:

* `attrs`: display attributes for the whole line, such as `BCred`.
* `inline`: 1 or `on` to read `@{...}` markers in `text`.
* `destination`: `o` the normal output (the default), `e` the error stream, `a` the alert stream, or `w` followed by a world name
  for that world's output.

```
/test echo("  indented  ")
/test echo("Danger", "BCred")
/test echo("@{Cgreen}ok@{n} fine", "", 1)
```

Output:

```
  indented  
Danger
ok fine
```

Here the colours do not show; on screen `Danger` is bold red and `ok` green. An unknown destination prints an error and returns 0.
See [[/echo]] for the command.

## send()

`send(text)` sends `text` to the current world as one line and returns 1, or 0 when it could not (no such world, not connected).
`send(text, world)` sends to a named world; an empty name means the current one. `send(text, world, flags)` takes flags: with `h`
the `SEND` hooks run first, as they do for typed text, and if one of them handles the line it is not sent. Other TinyFugue flag
letters (`o`, `1`, `n`, `u`, `0`, `f`) are accepted and change nothing; any other letter is an error.

```
/def -i getc = /test send(strcat("get ", {1}, " from corpse"))
```

`/getc sword` then sends `get sword from corpse`. With no connection the function prints `Not connected.` and returns 0. See
[[/send]] for the command, which can also send to every world.

## whatis()

`whatis(value)` returns the type of a value, which helps when a conversion surprises you:

| result | for |
|---|---|
| `string` | text |
| `int` | an integer |
| `decimal` | a real written as a number, or a duration |
| `float` | a real computed by a function such as `sqrt()` |
| `atime` | an absolute time, from `time()` or `mktime()` |
| `dtime` | a difference of two absolute times |

When the argument is a variable's name, the result starts with `id:` followed by the type of its value; a name with no variable
gives `id:` alone. A value set with `/set` is text until you use it as a number.

```
/set n=5
/echo $[whatis(n)] $[whatis("x")] $[whatis(3)] $[whatis(2.5)]
/echo $[whatis(sqrt(4))] $[whatis(time())] $[whatis(nosuchvar)]
```

Output:

```
id:string string int decimal
float atime id:
```

## Compatibility

TinyFugue-compatible, except that `eval()` ignores its second argument and `send()` acts on the `h` flag only.

## See also

[[Functions]], [[Patterns]], [[Triggers]], [[Expressions]], [[Option parsing with getopts()]]
