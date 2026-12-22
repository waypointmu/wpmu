---
title: /escape
topics: /escape
section: Commands
order: 100
---
# /escape

Puts a backslash in front of chosen characters in a piece of text. Use it when a script builds a command around text it does not
control, such as a name or a line from the game, so that quotes or pattern characters in that text cannot break the command.

## Usage

```
/escape characters text
```

`characters` is a single word listing the characters to escape. A backslash in the text is always escaped as well.

## Examples

```
/escape ' it's here
/escape *? a*b?c
/escape * plain\text
```

```
it\'s here
a\*b\?c
plain\\text
```

Making a trigger for exactly the text given, quotes and all. `$(...)` runs `/escape` and puts its result inside the `-t"..."` quotes:

```
/def exact = /def -msimple -t"$(/escape " %*)" = /echo matched: %%*
/exact He said "run" now
/trigger He said "run" now
```

```
matched: He said "run" now
```

## Details

* Called as a command, `/escape` prints the result; in `$(/escape ...)` or as the function `escape(characters, text)` it returns it.
* The characters to escape are the first word, so a blank cannot be one of them.
* Escape the quote character you are about to put the text inside (`'` or `"`), and, for glob or regexp patterns, the characters that
  are special there. A `simple` pattern (`-msimple`) has no special characters at all, which is often the easier choice.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[Patterns]], [[/replace]], [[String functions]], [[Quoting helpers]], [[/def]]
