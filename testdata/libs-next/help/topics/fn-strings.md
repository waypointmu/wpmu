---
title: String functions
topics: string functions, ascii(), char(), pad(), strcat(), strchr(), strcmp(), strlen(), strncmp(), strrchr(), strrep(), strstr(), substr(), tolower(), toupper()
section: Functions
order: 10
---
# String functions

These functions measure, search, cut, compare and build text. You call them inside an expression: in `$[...]`, in `/test`, in the
condition of `/if` or `/while`, or anywhere else [[Expressions]] are allowed.

A few rules hold for all of them:

* Positions count from 0. A negative position counts back from the end of the string.
* Lengths and positions are in characters, so an accented letter counts once.
* A position past the end is not an error: you get an empty string or -1.
* A number passed where text is expected is turned into its text first (`strlen(1000)` is 4).

The language has no operator that joins strings; use `strcat()`. For matching against a pattern see `regmatch()` on
[[Matching and evaluation functions]], and for colours and bold text see [[Attribute functions]].

## strlen()

`strlen(text)` returns the number of characters in `text`.

```
/echo $[strlen("a dark cave")] $[strlen("")] $[strlen("héllo")]
```

Output:

```
11 0 5
```

## substr()

`substr(text, start)` returns `text` from position `start` to the end; `substr(text, start, length)` returns at most `length`
characters from `start`. A negative `start` counts from the end.

```
/set room=The Wizard's Tower
/echo [$[substr(room, 4)]] [$[substr(room, 4, 6)]]
/echo [$[substr(room, -5)]] [$[substr(room, 99)]]
```

Output:

```
[Wizard's Tower] [Wizard]
[Tower] []
```

To capitalise a word: `strcat(toupper(substr(w, 0, 1)), substr(w, 1))`.

## strcat()

`strcat(a, b, ...)` takes one or more arguments, turns each into text and returns them joined with nothing between. Calling it with
no arguments is an error.

```
/set hp=42
/echo $[strcat("HP: ", hp, "/", 120)]
```

Output:

```
HP: 42/120
```

## strstr()

`strstr(text, part)` returns the position where `part` first appears in `text`, or -1 if it does not appear. `strstr(text, part,
start)` begins looking at position `start`. The match is exact, capital letters included.

```
/echo $[strstr("You hit the orc hard.", "orc")]
/echo r=$[strstr("You hit the orc.", "elf")]
/echo $[strstr("abcabc", "bc", 2)]
```

Output:

```
12
r=-1
4
```

A result of -1 at the very start of an `/echo` line would be read as an option, which is why the example puts `r=` in front.

## strchr()

`strchr(text, chars)` returns the position of the first character of `text` that is any one of the characters in `chars`, or -1.
Unlike `strstr()`, `chars` is a set of single characters, not a phrase. An optional third argument is the position to start at.

```
/set dbref=(#123PML)
/echo $[strchr(dbref, "#")] $[strchr("north-east", "-_ ")]
/echo $[0 + substr(dbref, strchr(dbref, "#") + 1)]
```

Output:

```
1 5
123
```

The last line works because a string used as a number is read up to its first non-digit, so `0 + "123PML"` is 123.

## strrchr()

`strrchr(text, chars)` is `strchr()` from the right: the position of the last character of `text` that is in the set `chars`, or -1.
An optional third argument is the position to search back from.

```
/set file=maps/zone.7.txt
/echo $[strrchr(file, ".")] $[substr(file, strrchr(file, ".") + 1)]
```

Output:

```
11 txt
```

## strcmp()

`strcmp(a, b)` compares two strings by character code. It returns 0 when they are equal, a negative number when `a` sorts first and
a positive number when `b` does. Capital letters sort before small ones. The number is the difference between the first two
characters that differ, but only its sign is worth relying on.

```
/echo $[strcmp("apple", "apple")] $[strcmp("apple", "banana")]
/echo $[strcmp("Zed", "abe") < 0]
```

Output:

```
0 -1
1
```

For a plain equality test the `=~` and `!~` operators are shorter: see [[Expressions]].

## strncmp()

`strncmp(a, b, n)` compares only the first `n` characters of each string, with the same result as `strcmp()`. It is the usual
way to test a prefix.

```
/echo $[strncmp("hello", "help", 3)] $[strncmp("hello", "help", 4)]
```

Output:

```
0 -4
```

## strrep()

`strrep(text, n)` returns `text` repeated `n` times, or an empty string when `n` is 0 or less. It is handy for rulers and bars.

```
/set hp=7
/echo [$[strrep("#", hp)]$[strrep(".", 10 - hp)]] $[strrep("-=", 5)]
```

Output:

```
[#######...] -=-=-=-=-=
```

## pad()

`pad(text, width, text, width, ...)` lays out columns. Each text is padded with spaces to the size of its width and the results are
joined. A positive width puts the padding on the left (the text is right-aligned); a negative width puts it on the right. A text
longer than its width is not cut, so cut it with `substr()` first if a column must stay narrow. Numbers may stand in for texts.

```
/echo [$[pad("Name", -8, "Lvl", 4, "HP", 6)]]
/echo [$[pad("Gandalf", -8, 30, 4, 412, 6)]]
```

Output:

```
[Name     Lvl    HP]
[Gandalf   30   412]
```

## tolower() and toupper()

`tolower(text)` returns `text` in small letters and `toupper(text)` in capitals. With a second argument `n`, only the first `n`
characters change. Accented letters change too.

```
/echo $[toupper("level up!")] $[tolower("The ORC Attacks")]
/echo $[tolower("HeLLo", 2)] $[toupper("élan")]
```

Output:

```
LEVEL UP! the orc attacks
heLLo ÉLAN
```

## ascii()

`ascii(text)` returns the code of the first character of `text`, or 0 for an empty string. For the plain ASCII range this is the
character's code (`ascii("A")` is 65). For an accented or other non-ASCII character it is the first byte of that character's UTF-8
form, not its Unicode number: `ascii("é")` is 195.

```
/echo $[ascii("A")] $[ascii("abc")] $[ascii("")]
```

Output:

```
65 97 0
```

## char()

`char(code)` returns the character with that code: `char(65)` is `A` and `char(27)` is the escape character. Codes from 256 up give
the Unicode character (`char(8364)` is the euro sign). Codes 128 to 255 give a single raw byte, which on its own is not valid UTF-8
text, so use the Unicode number of a character above 255 or type the character itself. Avoid `char(0)`.

```
/echo $[char(65)]$[char(66)]$[char(67)] $[strlen(char(27))]
/echo $[char(8364)]
```

Output:

```
ABC 1
€
```

## Compatibility

All of these are TinyFugue-compatible, with two differences on text outside ASCII: `strlen()`, `substr()`, the position functions,
`tolower()` and `toupper()` work on whole characters (TinyFugue counts bytes and changes case byte by byte), and `char()` above 255
returns a UTF-8 character.

## See also

[[Functions]], [[Expressions]], [[Matching and evaluation functions]] (`replace()`, `regmatch()`), [[/first, /last, /nth and /rest]],
[[/split]], [[Characters and encodings]]
