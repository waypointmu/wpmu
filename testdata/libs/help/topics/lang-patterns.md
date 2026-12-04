---
title: Patterns
topics: patterns, pattern, glob, regexp, regexps, regular expressions, pcre, pcre syntax, simple patterns
section: Scripting language
order: 110
---
# Patterns

A pattern describes the text you are looking for. Triggers use one to pick game lines, hooks use one to pick event arguments, and commands
such as `/list`, `/purge` and `/recall` use one to choose what they show. The language has four pattern styles:

| Style | Matches when | Upper and lower case |
|---|---|---|
| `glob` | the whole text fits a wildcard pattern (the default) | ignored |
| `regexp` | a regular expression matches anywhere in the text | ignored unless the pattern has a capital letter |
| `simple` | the text is exactly the pattern | must match |
| `substr` | the text contains the pattern somewhere | must match |

## Choosing a style

* For one macro, give `-m style` to `/def` (or to `/list`, `/purge`, `/recall` and the other commands that take patterns).
* For everything you define afterwards, set `%matching`: `/set matching=regexp`. It starts as `glob`.
* `-P` (partial attributes) needs a regexp, so `/def -P...` makes the trigger a regexp even without `-m`.

The style is fixed when the macro is defined. Changing `%matching` later does not change macros you already have.

```
/def -msimple -t'Exactly this' si = /echo simple hit
/trigger Exactly this
/trigger exactly this
/def -msubstr -t'orc' sub1 = /echo substr hit
/trigger A big orc
/trigger A big ORC
```

```
simple hit
substr hit
```

## Glob patterns

A glob is ordinary text with a few wildcards. It must match the **whole** text, and it ignores case.

| In the pattern | Matches |
|---|---|
| `*` | any run of characters, or none |
| `?` | exactly one character |
| `[abc]` | one of the characters listed |
| `[a-z]` | one character in the range |
| `[^abc]` | one character not listed |
| `{bob\|ann}` | one whole word from the list |
| `\*`, `\?`, `\[`, `\{` | that character itself |
| anything else | itself |

You can try globs with the `=/` operator, which is true when a string matches (`!/` is its opposite):

```
/def globs = /echo $["You hit the ORC" =/ "*orc"] $["dog" =/ "d?g"] \
  $["dg" =/ "d?g"]
/globs
```

```
1 1 0
```

### Word lists in braces

`{word|word|...}` matches exactly one of the words, as a whole word: the braces must sit at the start or end of the pattern, next to a
space, or next to a wildcard. The words can contain wildcards, but inside braces those never match a space, and a word list cannot itself
contain a space.

```
/def words = /echo $["Bob waves" =/ "{bob|ann} *"] \
  $["Bobby waves" =/ "{bob|ann} *"]
/words
```

```
1 0
```

A pattern that could never match is refused when you define it:

```
/def -t'x{foo}' x2 = /echo
```

```
% DEF -t: glob error: 'x' before '{' can never match
```

The other such errors are an unclosed `{` or `[`, a space inside braces, and braces inside braces.

### Matching a wildcard character

Put a backslash before it. In a trigger pattern one backslash is enough:

```
/def -t'a\*b' star = /echo literal star
/trigger a*b
/trigger aab
```

```
literal star
```

Inside `/echo` text or an expression string, a backslash is itself removed once by substitution, so there you write two: `"a\\*b"`.

## Regular expressions

Choose `-mregexp` when you need to pull pieces out of a line, match repetition such as "one or more digits", or match part of a line
without surrounding it with stars. WaypointMU's regexps are PCRE-compatible, the same dialect TinyFugue uses, so expressions written for
TinyFugue or Perl work unchanged.

```
/def -mregexp -t'\bwolf\b' wolf = /echo [%PL] [%P0] [%PR]
/trigger A grey wolf howls.
/trigger The werewolf howls.
```

```
[A grey ] [wolf] [ howls.]
```

In a regexp trigger, `%P0` is the matched text, `%P1`, `%P2` ... are the groups in order of their opening parenthesis, and `%PL` and
`%PR` are the text before and after the match. A group that took no part in the match is empty. Elsewhere, the `regmatch()` function
tests a regexp and sets the same `%P` values for the rest of the macro that called it (see [[Matching and evaluation functions]]).

### What to expect

* **Not anchored.** A regexp matches anywhere in the line. Add `^` and `$` to match a whole line.
* **Smart case.** A pattern with no capital letters ignores case; a pattern with any capital letter is case-sensitive. Start the pattern
  with `(?i)` or `(?-i)` to force one or the other.
* **Dot matches everything**, including a newline character, and `$` matches only at the very end of the text.
* **Unicode.** Text is UTF-8: `.` is one character, `\w`, `\d` and `\b` understand accented letters, and Unicode classes such as
  `\p{L}` work.
* **Braces count.** `\d{3}` means three digits. Because braces in a regexp once meant something else, the language warns when a pattern
  has `{` followed by a digit or comma; `/set warn_curly_re=off` silences the warning. To match a brace itself write `\{`.

### Supported syntax

Character classes and POSIX classes (`[[:alpha:]]`), anchors and `\b`, greedy, lazy (`*?`) and possessive (`*+`) repeats, counted
repeats, groups, non-capturing groups `(?:...)`, named groups `(?<name>...)` (still read by number as `%P1`...), alternation,
backreferences such as `\1`, lookahead and lookbehind, atomic groups and inline options such as `(?i)`.

Two PCRE features are not supported: recursion and subroutine calls (`(?R)`, `(?1)`, `(?&name)`) and backtracking control verbs such as
`(*SKIP)` and `(*FAIL)`. A pattern that uses them is refused with an error ("recursion and subroutine calls are not
supported") and never matches: `regmatch('(a(?1)?b)', 'aabb')` reports that error and returns 0.

## Simple and substr

`simple` compares the whole text exactly, character for character, and is the right choice for a fixed line such as a particular prompt.
`substr` looks for the pattern anywhere in the text. Both care about upper and lower case, and neither has any special characters.

## From glob to regexp

| Regexp | The same as a glob |
|---|---|
| `orc` | `*orc*` |
| `^You hit the orc$` | `You hit the orc` |
| `\borc\b` | `*{orc}*` |
| `^(bob\|ann) ` | `{bob\|ann} *` |
| `foo.*bar` | `*foo*bar*` |
| `^\S+ whispers,` | `{*} whispers,*` |
| `zo+m` | no glob can say "one or more" |

## Common mistakes

* A glob is anchored at both ends, a regexp at neither.
* Globs ignore case; `simple` and `substr` do not, and a regexp with a capital letter does not.
* `=~` is not a regexp test: it compares two strings for exact equality. Use `regmatch()` for a regexp and `=/` for a glob.
* A `{...}` word list matches whole words only: `{orc}*` does not match `orcs are here`.
* Variables are not expanded in a trigger pattern. See [[Triggers]].
* In a regexp, `. ( ) [ ] { } * + ? \ ^ $ |` are operators. Put a backslash before one to match it literally.
* Patterns like `(a+)+$` can take a very long time on a long line that does not match. Keep regexps simple and specific.

## Compatibility

TinyFugue-compatible, with one difference: the regexp features listed as not supported above are accepted by TinyFugue but not here.

## See also

[[Triggers]], [[Hooks]], [[Priority and fall-through]], [[Expressions]], [[Matching and evaluation functions]], [[Substitution]], [[/def]]
