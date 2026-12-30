---
title: List utilities
topics: lisp, lisp.tf, list, /car, /cdr, /cadr, /cddr, /caddr, /cdddr, /length, /reverse, /mapcar, /maplist, /remove, /unique
section: Library
order: 20
---
# List utilities

`lisp.tf` treats a line of words as a list and gives you commands to take it apart, count it, reverse it and run a command on each
word. The names come from the Lisp language. Load it with:

```
/require lisp.tf
```

Several other library files load it for you (`textutil.tf`, `quoter.tf`, `tools.tf`, `complete.tf`, `stack-q.tf`, `world-q.tf`), and
`world-q.tf` is loaded at startup, so it is usually already there.

Words are separated by spaces. Each command returns its result, so you use it inside `$(...)` or call it as a function.

## Taking a list apart

| Command | Returns | Example result for `red green blue` |
|---|---|---|
| `/car list` | the first word | `red` |
| `/cdr list` | everything after the first word | `green blue` |
| `/cadr list` | the second word | `green` |
| `/cddr list` | everything after the second word | `blue` |
| `/caddr list` | the third word | `blue` |
| `/cdddr list` | everything after the third word | (empty) |
| `/length list` | the number of words | `3` |

```
/echo $(/car red green blue)
red
/echo $(/cdr red green blue)
green blue
/echo $(/length red green blue)
3
```

Called as a function, each argument counts as one word, so `length("a b c")` is 1 and `length("a", "b")` is 2.

## Changing a list

```
/reverse list
/remove word list
/unique list
```

`/reverse` returns the words in the opposite order. `/remove` returns the list without any copy of the word (compared exactly, case
included). `/unique` keeps the first copy of each word and drops later repeats.

```
/echo $(/reverse red green blue)
blue green red
/echo $(/remove green red green blue green)
red blue
/echo $(/unique a b a c b d)
a b c d
```

## Running a command on each word

```
/mapcar command list
/maplist command list
```

`/mapcar` runs the command once for each word, with the word as its argument. `/maplist` runs it first with the whole list, then
without the first word, and so on, until the list is empty.

```
/mapcar /echo red green blue
red
green
blue
/maplist /echo red green blue
red green blue
green blue
blue
```

A typical use is to apply a command to several names at once, for example `/mapcar /unworld oldmud testmud`.

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name. `/first`, `/rest`, `/last` and `/nth` (built in, see
[[/first, /last, /nth and /rest]]) cover the same ground and do not need this file.

## See also

[[/first, /last, /nth and /rest]], [[/shift]], [[/split]], [[Other library files]] (stacks and queues), [[The script library]]
