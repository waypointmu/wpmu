---
title: Characters and encodings
topics: 8-bit, 8 bit, characters, character set, iso-8859-1, iso-8859, iso 8859, latin1, international, i18n, internationalization, internationalisation, locale, utf-8, charset, encoding
section: Scripting language
order: 220
---
# Characters and encodings

WaypointMU works in Unicode from end to end. Text from a game is turned into UTF-8 as it arrives, your scripts handle it as UTF-8, and what
you send is turned back into whatever the game expects. Accented letters, other alphabets, symbols and box-drawing characters all show
and match as they should, with no locale settings to get right.

## What the clients do with a game's text

* **UTF-8 by default.** Every connection starts out reading and sending UTF-8.
* **Latin-1 fallback.** Older games often send ISO-8859-1 (Latin-1) accented letters, which are not valid UTF-8. A byte that is not part of
  valid UTF-8 is read as the Latin-1 character with that number, so `é` from an old game still shows as `é` instead of a question mark.
  You do not have to set anything for this.
* **Negotiation.** If the game uses the telnet CHARSET option, the client accepts UTF-8 when it is offered, otherwise ISO-8859-1, and
  switches both directions to it. In ISO-8859-1 mode, characters you type that Latin-1 cannot represent are sent as `?`.
* **Your terminal.** wpmu draws with UTF-8 and expects a UTF-8 terminal; nearly every modern terminal is one. The WaypointMU Client
  needs nothing: its window is always Unicode.

[[Telnet and game protocols]] lists every option the clients negotiate.

## Characters in scripts

Strings in the scripting language are UTF-8, and the string functions count **characters**, not bytes:

```
/def cafe = /echo $[strlen("café")] $[substr("café", 3, 1)] \
  $[toupper("café")]
/cafe
```

```
4 é CAFÉ
```

* `strlen()`, `substr()`, `strchr()`, `pad()` and the other [[String functions]] treat `é` as one character.
* Regular expressions understand Unicode: `.` is one character, `\w` and `\b` include accented letters, and classes such as `\p{L}`
  (any letter) work. Case-insensitive regexps fold accented capitals too. See [[Patterns]].
* Glob patterns ignore case only for the plain letters A to Z: `"Café" =/ "café"` is true, but `"CAFÉ" =/ "café"` is false. When case
  matters for accented text, use a regexp, or a glob character class such as `[éÉ]`.
* `char(n)` gives the character with Unicode number `n` for numbers above 255 (`char(8364)` is `€`). For 128 to 255 it gives a single raw
  byte, which is not valid UTF-8; and `ascii()` returns the first byte of a character, so `ascii("é")` is 195. Use these two for plain
  ASCII (0 to 127), where they are exact.

## Typing non-ASCII text

Type or paste any character your keyboard or system input method produces: both clients pass it through as one character. In wpmu, the
Alt (Meta) key is read as an Escape prefix, so `Alt-b` reaches key bindings as `^[b` (see [[Key bindings in scripts]]).

## Settings kept for compatibility

These variables exist so that TinyFugue scripts that set or read them keep working. The clients do not change their behaviour because of
them.

| Variable | Default | Note |
|---|---|---|
| `%default_charset` | `UTF-8` | recorded with each new world; connections still start in UTF-8 |
| `%istrip` | `off` | stripping the high bit from input is not supported; the setting has no effect |
| `%meta_esc` | `nonprint` | accepted, no effect |
| `%LANG`, `%LC_ALL`, `%LC_CTYPE` | empty | a locale is not needed: text is always UTF-8 |
| `%LC_TIME` | empty | `ftime()` writes day and month names in English regardless |

## When characters look wrong

* **Boxes or `?` in wpmu**: your terminal or its font lacks the character, or the terminal is not set to UTF-8. Try another font, or check
  your terminal's encoding setting.
* **Two odd characters where one accented letter should be** (such as `Ã©` for `é`): the game is sending UTF-8 but the text was read
  as Latin-1 somewhere along the way, usually by a proxy or relay between you and the game. Connect directly to check.
* **Your accented letters reach the game as `?`**: the game negotiated ISO-8859-1 and the character is outside Latin-1.

## Compatibility

TinyFugue reads and sends text using your system's locale and treats the high bit according to `%istrip` and `%meta_esc`. WaypointMU always
works in UTF-8 with the Latin-1 fallback described above, so the locale variables do not change anything.

## See also

[[String functions]], [[Patterns]], [[Telnet and game protocols]], [[Key bindings in scripts]], [[Special variables]]
