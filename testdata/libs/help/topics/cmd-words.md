---
title: /first, /last, /nth and /rest
topics: /first, /last, /nth, /rest
section: Commands
order: 100
---
# /first, /last, /nth and /rest

Pick words out of a list: the first, the last, the nth, or everything but the first. They print the result as commands and return it
when used in `$(...)` or as functions.

## Usage

```
/first words...
/last words...
/nth n words...
/rest words...
```

## Examples

```
/first north south east
/last north south east
/nth 2 north south east
/rest north south east
```

```
north
east
south
south east
```

Capturing the result in a macro:

```
/def dirs = /let d=$(/last %*)%; /echo the last exit is %d
/dirs north south east
```

```
the last exit is east
```

As functions, give each word as a separate argument:

```
/def pick = /echo $[nth(2, "red", "blue", "hat")]
/pick
```

```
blue
```

## Details

* Words are separated by blanks; quotes do not group them: `/first "big sword" dagger` gives `"big`.
* `/nth` counts from 1. A position of 0, or past the end, gives an empty result.
* With no words, each gives an empty result.
* As functions, `first(...)`, `last(...)`, `nth(n, ...)` and `rest(...)` expect the words as separate arguments; a single string such
  as `{*}` is not split into words. To pick from a line of text, use the command form: `$(/nth 2 %*)`.
<!-- tui -->
* In wpmu, `/last` typed by you with no words or one number is not this command: it reads back the last lines the game sent ([[Screen-reader mode]]). With any other words, or from a script, it is the command above.
<!-- end -->

## Compatibility

TinyFugue-compatible. They come from the standard library; WaypointMU runs them natively.

## See also

[[/shift]], [[/split]], [[List utilities]], [[String functions]]
