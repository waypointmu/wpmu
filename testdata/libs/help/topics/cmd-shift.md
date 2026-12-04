---
title: /shift
topics: /shift
section: Commands
order: 100
---
# /shift

Drops the first argument of the running macro, so `%2` becomes `%1`, `%3` becomes `%2` and so on. It is the usual way to walk through a
list of arguments one at a time, or to take one word off the front.

## Usage

```
/shift [count]
```

`count` (default 1) is how many arguments to drop.

## Examples

```
/def each = /while ({#}) /echo item: %1%; /shift%; /done
/each sword shield helm
```

```
item: sword
item: shield
item: helm
```

Take the first word off, then use the rest:

```
/def target = /let who=%1%; /shift%; /echo cast %* at %who
/target Bob fire ball
```

```
cast fire ball at Bob
```

Dropping several at once:

```
/def args = /echo [%*] %#%; /shift 2%; /echo [%*] %#
/args a b c d
```

```
[a b c d] 4
[c d] 2
```

## Details

* `%*`, `%#`, `{1}` and every other argument reference change together, and `%{-1}` counts from the new first argument.
* Shifting more arguments than there are leaves none: `%#` is 0.
* The macro's original arguments cannot be brought back; save what you need in a `/let` variable first.
* Outside a macro there are no arguments, and `/shift` does nothing.

## Compatibility

TinyFugue-compatible.

## See also

[[/while]], [[Substitution]], [[/first, /last, /nth and /rest]], [[Macros]]
