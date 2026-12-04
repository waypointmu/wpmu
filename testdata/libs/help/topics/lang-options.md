---
title: Command options
topics: options, -, --, command options
section: Scripting language
order: 25
---
# Command options

Many commands take **options**: single letters after a `-` that change what the command does, such as `-a` in `/echo -aB text` or
`-t` in `/def -t'pattern'`. All commands write their options the same way, and so can your own macros (see
[[Option parsing with getopts()]]). This page gives the rules; each command's page lists the options it has.

## Where options go

Options come straight after the command name, before anything else. The first word that does not start with `-` ends them, and the
rest of the line is the command's ordinary argument:

```
/echo -aB Watch out!
```

Here `-aB` is an option and `Watch out!` the text to show (in bold).

## Flags and options with values

There are three kinds of option:

| Kind | Written | Example |
|---|---|---|
| a flag, on or off | the letter alone | `/def -F ...`, `/connect -q world` |
| an option with a text value | the letter and the value, with no space between | `/echo -wTwoTowers hi`, `-t'You see *'` |
| an option with a number | the letter and a number or an expression, with no space | `/def -p5 ...`, `/def -p(10*2) ...` |

Some commands also have options that take a time, such as `-t1:30` (hours and minutes) or `-t90` (seconds).

* **Flags can share a dash.** `/def -Fi` is the same as `/def -F -i`. A letter that takes a value may come last in the group:
  `-Fp5` is `-F -p5`.
* **The value is attached.** It starts right after the letter and runs to the next blank. `-p 5` gives `-p` an empty value (an
  error for a number) and makes `5` the first ordinary word.
* **Quote a value that contains blanks** with `'...'`, `"..."` or `` `...` ``. Inside the quotes, write the same quote character as
  `\'` (or `\"`) and a backslash as `\\`.
* **Numeric values are expressions**, worked out once when the command runs: `-p(10*2)` is priority 20. Quote an expression that
  contains blanks: `-p'base + 1'`. See [[Expressions]].

```
/def -Fi -p2+3 -t'You see *' seen = /echo saw
/list -i seen
% 751: /def -i -Fp5 -mglob -t'You see *' seen = /echo saw
/def -t'can\'t stop' cs = /echo x
```

(`/list` shows the number the macro was given; yours will differ.)

## Ending the options early

A word that is just `-` or `--` ends the options and is removed. Use it when the ordinary argument itself starts with a dash:

```
/echo -- -n is just text
-n is just text
/echo - also text
also text
```

`--` followed directly by more characters, such as `--x`, is an error.

## Mistakes

An unknown letter stops the command. The client names the letter and then lists the options the command accepts, with `<string>`,
`<integer>` or `<time>` after the letters that take a value:

```
/echo -x hi
% echo -x: invalid option
% echo: options: -a<string> -poerA -w<string>
```

Writing `-?` is a quick way to get that list. A value of the wrong kind is reported the same way, naming the option:

```
/def -p 5 sp = /echo y
% DEF -p: expression syntax error: expected operand, found end of body.
```

## Options in your own macros

A macro sees its options as ordinary arguments. Call `getopts()` at the start of its body to read them with exactly these rules;
it sets local variables such as `opt_a` and removes the options from `%*`. See [[Option parsing with getopts()]].

## Compatibility

TinyFugue-compatible: the option syntax, the attached values, quoting, `-` and `--`, and the error messages are TinyFugue's.

## See also

[[Lines, commands and statements]] · [[Option parsing with getopts()]] · [[/def]] · [[/echo]] · [[Command reference]]
