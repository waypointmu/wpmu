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

## How the WaypointMU Client finds the charset

Each connection works out its charset itself, in this order:

1. **The game negotiates one.** If the game uses the telnet CHARSET option (RFC 2066) it sends a list, and the client picks from it:
   the charset you set for the world, if the game offers it; else UTF-8; else the first charset in the list that the client can read
   (an 8-bit one such as ISO-8859-1 before an ASCII-only name). A charset the client cannot read is never chosen; if none can be read
   the client answers REJECTED. The names are matched in any case and with their usual aliases (`latin1`, `ISO_8859-1`, `IBM819`,
   `cp1252`, `utf8`, `us-ascii`...). PennMUSH's `x-penn-def` is its own 8-bit set and is read as ISO-8859-1.
2. **The game does not negotiate.** The client starts with UTF-8 and looks at the bytes the game sends. Text that is valid UTF-8 stays
   UTF-8. Bytes that cannot be UTF-8 (a lone `é` byte) make it read the connection as Windows-1252, which is Latin-1 plus the
   typographic quotes and dashes older Windows-based games send. Plain ASCII text decides nothing. A connection that is not clear
   about it does not flip back and forth: it changes its mind at most twice.
3. **Otherwise** UTF-8.

What you type is sent in the charset in use. A character it has no byte for (an emoji to a Latin-1 game) is sent as `?`.

The client says what it found once, in the world's output: `% charset: UTF-8 (negotiated with the game)` or `% charset: WINDOWS-1252
(detected from the text; ...)`. If the world's setting is not the one the game agreed to, it says that too. [[/charset]] shows the
charset and how it was found at any time.

## Choosing a charset yourself

The world's **Encoding** setting is **Auto** unless you change it, and Auto is right for nearly every game. Set a specific charset only
for a game that sends legacy bytes and does not negotiate (for instance `latin1`, `cp437` or `big5`). It then:

* is used from the first byte, with no detection;
* wins a CHARSET negotiation whenever the game offers it. The game can still offer only something else (a Latin-1 world whose game
  offers only UTF-8 gets UTF-8, and the client tells you).

To try a charset without changing the world, use `/charset name` in the connection: it applies to that connection only and the next
connection starts from the world's setting again. `/charset -w name` also saves it as the world's setting, and `/charset -w auto`
returns the world to Auto. `/charset -l` lists the names.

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
| `%default_charset` | `UTF-8` | recorded with each new world; connections still start in UTF-8 and the client finds the charset out as above |
| `%istrip` | `off` | stripping the high bit from input is not supported; the setting has no effect |
| `%meta_esc` | `nonprint` | accepted, no effect |
| `%LANG`, `%LC_ALL`, `%LC_CTYPE` | empty | a locale is not needed: text is always UTF-8 |
| `%LC_TIME` | empty | `ftime()` writes day and month names in English regardless |

## When characters look wrong

* **Boxes or `?` in wpmu**: your terminal or its font lacks the character, or the terminal is not set to UTF-8. Try another font, or check
  your terminal's encoding setting.
* **Two odd characters where one accented letter should be** (such as `Ã©` for `é`): the game is sending UTF-8 but the text was read
  as Latin-1 somewhere along the way, usually by a proxy or relay between you and the game. Connect directly to check.
* **Your accented letters reach the game as `?`**: the game is using a charset that has no byte for the character (ISO-8859-1 has none
  for an emoji). `/charset` shows which one is in use and how it was found.
* **Accents look wrong although the game does not negotiate**: set the world's Encoding to the charset the game uses, or try
  `/charset name` first.

## Compatibility

TinyFugue reads and sends text using your system's locale and treats the high bit according to `%istrip` and `%meta_esc`. WaypointMU always
works in Unicode and finds each connection's charset as described above, so the locale variables do not change anything.

## See also

[[/charset]], [[String functions]], [[Patterns]], [[Telnet and game protocols]], [[Key bindings in scripts]], [[Special variables]]
