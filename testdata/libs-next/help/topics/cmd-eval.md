---
title: /eval
topics: /eval, eval
section: Commands
order: 100
---
# /eval

Runs text as if it were a macro body: substitutes `%` references and `$[...]` in it, then executes it. Use it when a script builds a
command out of pieces, and at the prompt to try out substitutions while `%sub` is off.

## Usage

```
/eval [-s0] text
```

## Options

| Option | Meaning |
|---|---|
| `-s0` | do not substitute: run the text exactly as it is (`-soff` and `-sliteral` are the same) |

Without `-s0` (or with any other level, such as `-sfull`) the text is fully substituted.

## Examples

At the prompt, with substitution off, `/eval` expands what you type:

```
/set hp=40
/eval /echo You have %hp hit points, $[hp * 2] doubled.
```

```
You have 40 hit points, 80 doubled.
```

Building a variable reference from a parameter. The `%%` survives the macro's own substitution and becomes `%` for `/eval`:

```
/def showvar = /eval /echo %1 is %%{%1}.
/showvar hp
```

```
hp is 40.
```

Defining macros whose names are made up as the script runs:

```
/def mk = /eval /def greet_%1 = /echo Hi from %1!
/mk ann
/greet_ann
```

```
Hi from ann!
```

## Details

* The text may hold several commands separated by `%;`. The value of `/eval` is the value of the last command it ran.
* The text sees the parameters and local variables of the macro that called `/eval`. A `/let` inside the text makes a variable that ends
  with the `/eval`; to change the macro's own local, assign it with `/test name := value`.
* `/return` inside the text ends the `/eval`, not the macro around it.
* Inside a macro the text is substituted twice: once as part of the macro body, then again by `/eval`. Double the `%` and `$` of
  anything that should be substituted only the second time.
* **Be careful with text from the game.** Never `/eval` text that came from a trigger without checking it: a line such as
  `Bob says: %; /quit` would become a command. Use `/eval -s0` when you only mean to run a command line you built yourself, or
  avoid `/eval` and pass the text as an argument.
* As a function, `eval(text [, level])` does the same inside an expression.

## Compatibility

TinyFugue-compatible. TinyFugue's intermediate substitution levels (such as `-s1`) behave like full substitution here.

## See also

[[Substitution]], [[How a macro body runs]], [[/test]], [[/not]], [[Matching and evaluation functions]]
