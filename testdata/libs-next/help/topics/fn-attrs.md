---
title: Attribute functions
topics: attribute functions, decode_ansi(), encode_ansi(), decode_attr(), encode_attr(), strip_attr(), strcmpattr()
section: Functions
order: 40
---
# Attribute functions

Text on the screen can carry display attributes: colours, bold, underline, reverse and so on. The language writes them in two
ways. The `@{...}` form puts readable markers in the text, such as `@{BCred}Danger@{n}` (bold red, then back to normal). The
terminal form is the escape codes a game sends, such as ESC `[31m` for red. These functions convert between the forms, remove
attributes, and compare styled text. The attribute letters and colour names are listed in [[Display attributes and colours]].

## Values hold plain text

In WaypointMU a value (a variable, a function result, an argument) holds plain text only. Attributes belong to lines: a line from
the game keeps its colours while triggers and hooks see it, and the output commands colour what they print. So:

* To show coloured text, colour it as you print it: `/echo -p @{BCred}Danger@{n}`, `/echo -aBCred Danger`, or
  `echo("@{BCred}Danger@{n}", "", 1)`. See [[/echo]].
* To colour the line a trigger matched, use the trigger's own attributes (`/def -aBCred -t...`) or [[/substitute]].
* The functions below return the plain text of their result. A colour that `decode_attr()` reads is not kept in the value it
  returns, so `encode_attr(decode_attr(x))` gives back `x` without its markers, not `x` itself.

This is the main difference from TinyFugue, where a value can carry attributes from one function to the next.

## decode_attr()

`decode_attr(text)` reads the `@{...}` markers in `text` and returns the text without them; `@@` stands for a single `@`. A marker
that is not a valid attribute is an error: the function prints a message and returns an empty string.

`decode_attr(text, attrs)` also takes attributes for the whole string, and `decode_attr(text, attrs, inline)` with `inline` set to
0 or `off` leaves the markers in `text` alone, so text that happens to contain `@{` comes back unchanged.

```
/echo [$[decode_attr("@{BCred}Danger@{n} ahead")]]
/echo [$[strlen(decode_attr("@{BCred}Danger@{n}"))]]
/echo [$[decode_attr("a@@b")]] [$[decode_attr("@{B}x", "", 0)]]
```

Output:

```
[Danger ahead]
[6]
[a@b] [@{B}x]
```

## encode_attr()

`encode_attr(text)` returns `text` in the `@{...}` form. Since values hold plain text, there are no attributes to write out; what
it does is double every `@`, so the result can be passed safely to anything that reads markers (`/echo -p`, `decode_attr()`).

```
/echo [$[encode_attr("plain text")]] [$[encode_attr("user@host")]]
```

Output:

```
[plain text] [user@@host]
```

## strip_attr()

`strip_attr(text)` returns `text` with its attributes removed. A value has none, so it returns `text` unchanged; it is kept so that
scripts written for TinyFugue still run. To remove `@{...}` markers from text, use `decode_attr()`.

```
/echo [$[strip_attr("plain")]]
/echo [$[strip_attr(decode_attr("@{u}x@{n}"))]]
```

Output:

```
[plain]
[x]
```

## strcmpattr()

`strcmpattr(a, b)` compares two strings with their attributes. It returns 0 when they are equal, -1 when `a` sorts first and 1
when `b` does. Because values carry no attributes, it compares the text.

```
/echo [$[strcmpattr("abc", "abc")]] [$[strcmpattr("abc", "abd")]]
```

Output:

```
[0] [-1]
```

## encode_ansi()

`encode_ansi(text)` returns `text` with its attributes written as terminal escape codes, for writing to a file or a program that
understands them. A plain value has no attributes, so it comes back as it was.

```
/echo [$[encode_ansi("plain")]]
```

Output:

```
[plain]
```

## decode_ansi()

`decode_ansi(text)` reads terminal escape codes (the basic colours, the 16-colour and 256-colour forms, bold and the rest) and
returns the text without them. Use it on text you read from a file or a log that still has the game's colour codes in it. When
`expand_tabs` is on, tabs become spaces to the next multiple of `tabsize` (see [[Special variables]]).

```
/set esc=$[char(27)]
/set raw=$[strcat(esc, "[1;31mred", esc, "[0m done")]
/echo [$[decode_ansi(raw)]] $[strlen(raw)] $[strlen(decode_ansi(raw))]
```

Output:

```
[red done] 19 8
```

## Compatibility

The names, arguments and errors are TinyFugue's. The results differ because values hold plain text, as described at the top of
this page.

## See also

[[Functions]], [[Display attributes and colours]], [[/echo]], [[/substitute]], [[String functions]]
