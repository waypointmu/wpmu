---
title: /test
topics: /test
section: Commands
order: 100
---
# /test

Evaluates an expression. Use it to change variables with assignments (`:=`, `+=`, `++`), to call functions for what they do (such as
`regmatch()`), or to compute a value that the next command reads from `%?`.

## Usage

```
/test expression
```

The whole rest of the line is the expression. Its value is the command's return value.

## Examples

Assignments and functions:

```
/set gold=10
/test gold := gold * 3
/test regmatch('^(\w+) tells you: (.*)$', 'Bob tells you: hello')
/def show = /echo gold=%gold, %P1 said "%P2"
/show
```

```
gold=30, Bob said "hello"
```

Counting inside a macro:

```
/def count = /let n=0%; /test ++n%; /test n += 5%; /echo n=%n
/count
```

```
n=6
```

The value is the return value, readable as `%?` by the next command:

```
/def check = /test strlen({1}) > 3%; /echo long: %?
/check sword
/check axe
```

```
long: 1
long: 0
```

## Details

* `/test` does not create a scope of its own: assignments change the running macro's locals, or the globals.
* Variables are written by name in expressions (`gold`, not `%gold`), and macro parameters as `{1}`, `{*}`.
* When `/test` is in a macro, the line is substituted before the expression is evaluated, so a literal `$` must be written `$$`.
* An error in the expression prints a message such as `% expression syntax error: expected operand, found end of body.` and returns 0.
* `test(text)` is the same as a function. `$[expression]` puts an expression's value into a line instead; see [[Expressions]].
* `/if (expression)` and `/while (expression)` test an expression directly; there is no need for `/test` there.

## Compatibility

TinyFugue-compatible.

## See also

[[Expressions]], [[/expr]], [[/eval]], [[/if]], [[/return and /result]], [[Functions]]
