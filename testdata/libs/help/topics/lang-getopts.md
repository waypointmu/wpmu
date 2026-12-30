---
title: Option parsing with getopts()
topics: getopts, getopts()
section: Scripting language
order: 210
---
# Option parsing with getopts()

`getopts()` lets your own macros take options the way built-in commands do: `/mycmd -n3 -s'some text' arguments`. It reads the options
at the start of the macro's arguments, stores each in a local variable, and removes them, so the rest of the macro sees only the plain
arguments.

## Usage

```
getopts(spec)
getopts(spec, initial)
```

`spec` lists the option letters the macro accepts. A letter alone is a flag; a letter followed by a symbol takes a value:

| In spec | Option | Stored in `opt_x` |
|---|---|---|
| `s` | `-s` | 1 |
| `c:` | `-cText` or `-c'two words'` | the text |
| `n#` | `-n5` | the whole number |
| `t@` | `-t90` or `-t1:30` | the time in seconds (`1:30` is an hour and a half) |

For every option given, `getopts()` sets the local variable `opt_` plus the letter. With a second argument, it first sets every
`opt_` variable in the spec to that value, so options that were not given have a known value; `""` and `0` are the usual choices.

It returns 1 when the options are valid. On an unknown option it prints an error and a summary of the accepted options, and returns 0;
your macro should then stop, normally with `/return 0`.

## Example

```
/def greet = \
  /if (!getopts("sn#c:", "")) /return 0%; /endif%; \
  /let msg=%{opt_c-Hello}, %*!%; \
  /if (opt_s) /let msg=$[toupper(msg)]%; /endif%; \
  /repeat -S $[opt_n > 1 ? opt_n : 1] /echo %msg
/greet world
/greet -n2 -c'Good morning' Ann
/greet -sn2 Dee
/greet -x Bob
```

```
Hello, world!
Good morning, Ann!
Good morning, Ann!
HELLO, DEE!
HELLO, DEE!
% greet -x: invalid option
% greet: options: -s -n<integer> -c<string>
```

`%{opt_c-Hello}` uses `Hello` when `-c` was not given (the initial value `""` counts as not given here). After `getopts()`, `%*`, `%1`
and `%#` refer to what is left after the options.

## How options are read

* Options come first. Reading stops at the first word that does not start with `-`, so `/greet Bob -s` leaves `-s` as an argument.
* Flags can be combined: `-sn2` is `-s -n2`.
* A value is attached to its letter: `-n5`, `-cHi`. A value with spaces is quoted with `"`, `'` or a backquote, and a backslash inside
  the quotes keeps the next character as it is.
* Do not put a space between the letter and its value: `-n 3` sets `opt_n` to 0 and leaves `3` as an argument.
* `--` ends the options, so the next word is an argument even if it starts with `-`. A lone `-` does the same.
* Option letters are case-sensitive: `a` and `A` are different options.

```
/greet -- -n2 is not an option
```

```
Hello, -n2 is not an option!
```

## Rules and limits

* `getopts()` works only inside a macro called as a command. Called from the command line it says
  `getopts may only be called from a command.` and returns 0.
* With the second argument, the spec may contain only letters and the three value symbols; anything else is reported as an invalid
  option specifier.
* The `opt_` variables are local to the macro, like `/let` variables, and are visible to macros it calls.
* Without the second argument, an option that was not given leaves its variable alone: it may be unset, or hold a value from a macro
  further up the call chain. Pass an initial value to avoid surprises.

## /shift

`/shift n` drops the first `n` arguments (one if you leave `n` out), for macros that take arguments one by one:

```
/def each = /while ({#}) /echo item: %1%; /shift%; /done
/each x y z
```

```
item: x
item: y
item: z
```

See [[/shift]].

## Compatibility

TinyFugue-compatible. The script library uses `getopts()` throughout, so its commands accept options exactly as TinyFugue's do.

## See also

[[Command options]], [[Macros]], [[Variables]], [[/shift]], [[/return and /result]], [[Substitution]]
