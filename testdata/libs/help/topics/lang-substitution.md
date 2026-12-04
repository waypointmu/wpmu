---
title: Substitution
topics: substitution, subs, summary, positional parameters, %-substitution
section: Scripting language
order: 50
---
# Substitution

Substitution is how a macro body gets its values. Just before each statement of a body runs, forms such as `%name`, `%1` and
`$[hp * 2]` are replaced with text: the value of a variable, an argument, the result of an expression. This page lists every form.

## When it happens

Substitution is done on:

* a **macro body**, statement by statement, each time the macro runs ([[How a macro body runs]]);
* the text given to `/eval`, and the commands run by `/repeat`, `/for` and `$(...)`;
* what you type, but only when the special variable `sub` is `on` or `full` (it is `off` unless you change it).

It is not done on the lines of a script file, on trigger patterns, or on text from the game. It is a single pass from left to right:
text that a substitution puts in is never substituted again.

## Summary

| Form | Becomes |
|---|---|
| `%name`, `%{name}` | the value of variable `name` |
| `%{name-text}` | the value, or `text` if the variable is empty or not set |
| `%1`, `%2`, ... `%{12}` | an argument of the macro: the first word, the second... |
| `%0` | the name of the running macro |
| `%*`, `%{*}` | all the arguments |
| `%#`, `%{#}` | how many arguments there are |
| `%{-n}` | all the arguments except the first `n` |
| `%L`, `%{Ln}` | the last argument; the `n`th from the end |
| `%{-L}`, `%{-Ln}` | all the arguments except the last one (or last `n`) |
| `%R` | one of the arguments, picked at random |
| `%P0` ... `%P9`, `%PL`, `%PR` | parts of the last regular expression match |
| `%?` | the return value of the last command |
| `%;` | not a value: it separates statements |
| `%\|` | not a value: it separates statements and pipes one into the next |
| `%%` | a single `%` |
| `$[expression]` | the value of the expression |
| `$(command)` | what the command prints |
| `${name}` | the body of macro `name`, as written |
| `$$` | a single `$` |
| `\char`, `\code` | the character itself, or the character with that code |

Any of the `%{...}` forms can have a default: `%{1-none}`, `%{*-nothing given}`, `%{L-?}`.

## Variables

`%name` and `%{name}` put in a variable's value. Use the braces when the name is followed by a letter, digit or `_`, which would
otherwise be read as part of the name. A variable that is not set gives nothing.

```
/set v=hello
/def a = /echo [%v] [%{v}] [%{v}world] [%vworld]
/a
[hello] [hello] [helloworld] []
```

`%vworld` asked for a variable called `vworld`. Local variables made with `/let` are found before global ones ([[Variables]]).

## Positional parameters

The words after a macro's name are its **positional parameters**:

```
/def args = /echo name=%0 count=%# first=%1 second=%2 all=[%*]
/args one two three
name=args count=3 first=one second=two all=[one two three]
/def slice = /echo [%{-1}] [%{-2}] [%{L}] [%{L2}] [%{-L}] [%{-L2}]
/slice a b c d
[b c d] [c d] [d] [c] [a b c] [a b]
```

* A parameter that was not given is empty; there is no highest number.
* Blanks at the end of the arguments are dropped; blanks between words are kept in `%*`.
* `L`, `R` and `P` must be capitals.
* The words come from different places depending on how the macro was called: the text after `/name`, one parameter per argument
  of a function call `name("x y", "z")`, the words of the line for a trigger ([[Triggers]]), or the event's details for a hook
  ([[Hooks]]). `/eval`, `/if` and `/while` share the parameters of the macro they run in.
* `/shift` drops parameters from the front ([[/shift]]), and `getopts()` removes options ([[Option parsing with getopts()]]).

Inside an expression, write parameters in braces without the `%`: `{1}`, `{*}`, `{#}`, `{L}` ([[Expressions]]).

## Defaults

`%{selector-default}` gives the default when the value would be empty. The default may contain substitutions of its own:

```
/set n=3
/def greet = /echo hello, %{1-stranger}! pick %{2-$[n*2]}
/greet
hello, stranger! pick 6
/greet Ana 9
hello, Ana! pick 9
```

Without braces, `%1-text` also works, but the default runs to the next blank and is swallowed even when it is not used, so
`[%1-queue]` loses its `]` when `%1` is set. Prefer the braces.

## Regular expression matches

After a regular expression matches, in a trigger with `-mregexp` or after a successful `regmatch()`, `%P0` is the whole matched
text, `%P1` to `%P9` the parts in parentheses, `%PL` the text before the match and `%PR` the text after it:

```
/def rx = /if (regmatch("(\\w+) gives you (\\d+) gold", {*})) \
    /echo who=%P1 amount=%P2 [%P0] [%PL] [%PR]%; /endif
/rx Then Bob gives you 12 gold coins.
who=Bob amount=12 [Bob gives you 12 gold] [Then ] [ coins.]
```

See [[Patterns]] and [[Matching and evaluation functions]].

## Expressions: $[...]

`$[expression]` works out the expression and puts in its value. Inside, variables are written without `%`:

```
/set hp=42
/set maxhp=60
/def status = /echo HP $[hp]/$[maxhp] ($[hp * 100 / maxhp]%%)
/status
HP 42/60 (70%)
```

See [[Expressions]].

## Command output: $(...)

`$(command)` runs the command, as a body of its own, and puts in what it printed. Several printed lines are joined with single
spaces. The command may hold several statements; write a `)` inside it as `\)`.

```
/def pair = /echo %{1}%; /echo %{2}
/def cap = /echo got: $(/pair left right)
/cap
got: left right
```

## Macro bodies: ${name}

`${name}` puts in the body of the macro `name` exactly as it was defined, without running it:

```
/def fragment = swing the sword
/def attack = /echo you ${fragment}
/attack
you swing the sword
```

## Escapes

| Write | To get |
|---|---|
| `%%` | `%` (a run of `n` percent signs becomes `n-1`) |
| `$$` | `$` (likewise) |
| `\` and a character | that character, with any special meaning removed: `\%`, `\$`, `\\` |
| `\` and digits | the character with that code: decimal (`\65`), octal with a leading `0` (`\0101`), hex with `0x` (`\0x41`) |

```
/def esc = /echo [\0x41] [\q] [\\] [\%x] [100\%]
/esc
[A] [q] [\] [%x] [100%]
/def lit = /echo 100%% of $$5 [%%%%] [$$$$]
/lit
100% of $5 [%%%] [$$$]
```

A `%` or `$` that does not start one of the forms above is left alone. With `/set backslash=off`, backslashes are kept as they are.

## Doubling for later

Each pass of substitution removes one level of `%%`, `$$` and `\\`. When a body defines another macro or hands a command to `/for`
or `/repeat`, the text is substituted once now and again later, so anything meant for later is doubled:

```
/def nest = /def inner = /echo inner %%{1}%%; /echo and more
/nest
/inner hi
inner hi
and more
```

[[How a macro body runs]] works through this in detail.

## Mistakes

A malformed substitution, such as `%{ 1}`, `%{-0}` or an unfinished `$[`, `$(` or `${`, is an error. The message names the macro,
and the whole macro stops, not only the statement:

```
/def bad2 = /echo [%{-0}]
/bad2
% bad2: illegal character '-' in substitution
```

A name that clashes with a selector, such as a variable called `L` or `1`, cannot be reached with `%` at all; `/set` warns you.

## Compatibility

TinyFugue-compatible. One small difference: a lone `$` followed by a blank is kept, where TinyFugue drops it. Write `$$` whenever
you mean a dollar sign. See [[TinyFugue compatibility]].

## See also

[[How a macro body runs]] · [[Expressions]] · [[Variables]] · [[Macros]] · [[Triggers]] · [[/eval]]
