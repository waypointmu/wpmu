---
title: /replace
topics: /replace
section: Commands
order: 100
---
# /replace

Replaces every occurrence of one piece of text with another in a string, and prints the result (or returns it, when called as a
function).

## Usage

```
/replace old new text
```

`old` and `new` are single words; `text` is the rest of the line.

## Examples

```
/replace cat dog the cat sat on the cat
```

```
the dog sat on the dog
```

The function form is easier inside macros, and its arguments may contain spaces:

```
/def fix = /echo $[replace("teh", "the", {*})]
/fix teh cat and teh dog
```

```
the cat and the dog
```

## Details

* The match is exact and case-sensitive: `/replace Cat dog the cat sat` changes nothing.
* Called as a command, `/replace` prints the result; in `$(/replace ...)` or as `replace()` in an expression, it returns it instead.
* Quotes are not special: `/replace "a" b ...` looks for the three characters `"a"`. To replace with or remove text containing spaces,
  use the function: `replace("old text", "", line)`.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[String functions]], [[Matching and evaluation functions]], [[/substitute]], [[/escape]]
