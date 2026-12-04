---
title: Display attributes and colours
topics: attributes, attrs, attribute, display attributes, hilites, gags, underline, reverse, flash, dim, bell, bold, color, colour, colors, colours, 256colors
section: Scripting language
order: 140
---
# Display attributes and colours

Display attributes say how a line looks (bold, underlined, red on blue) and a few things about how it is treated (hidden, kept out
of the log, ringing the bell). You write them as a short string of letters, such as `B` for bold or `BCred` for bold red, and use
them wherever a command takes attributes:

```
/def -aBCred -t"*tells you*" tells     colour every tell bold red
/hilite *pages you*                    the standard hilite
/gag *has connected.                   hide these lines
/echo -aCyellow,Cbgblue Look at me!    a coloured message
/echo -p Plain @{u}underlined@{n} plain
```

## The attribute letters

| letter | meaning |
|---|---|
| `B` | bold |
| `u` | underline |
| `r` | reverse (swap the text and background colours) |
| `i` | italic |
| `h` | hilite: whatever `%hiliteattr` says (bold, `B`, unless you change it) |
| `C`colour | text colour, for example `Cred` or `C208` |
| `Cbg`colour | background colour, for example `Cbgblue` |
| `E`, `W`, `I` | the attributes in `%error_attr`, `%warning_attr` and `%info_attr` (empty by default) |
| `g` | gag: the line is not shown |
| `G` | the line is not recorded in the history |
| `L` | the line is not written to log files |
| `A` | the line does not count as activity in a background world |
| `b` | ring the bell when the line is shown |
| `n` | none: no attributes (clears what is already there) |
| `x` | exclusive: replace the attributes already there instead of adding to them |
| `f`, `d` | flash and dim: accepted so old scripts load, but they change nothing |

Letters can be run together (`BuCred`) or separated with commas (`B,u,Cred`). A colour name must be followed by a comma or the end
of the string, so put colours last or separate them: `Cred,B`. An unknown letter is an error: `/echo -aZ text` reports
`invalid display attribute 'Z'`.

## Colours

There are 256 colours, by name or by number:

| numbers | names |
|---|---|
| 0 to 7 | `black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white` |
| 8 to 15 | `gray`, `brightred`, `brightgreen`, `brightyellow`, `brightblue`, `brightmagenta`, `brightcyan`, `brightwhite` |
| 16 to 231 | `rgb000` to `rgb555`: a 6 x 6 x 6 colour cube, each digit 0 to 5 for red, green and blue |
| 232 to 255 | `gray0` to `gray23`: a grey ramp from near black to near white |

Names are not case sensitive. `Crgb520` is an orange, `C208` the same colour by number, `Cgray12` a mid grey. A name that is not a
colour gives an error listing the valid ones.

## Where attributes are used

* **Triggers and hooks**: `/def -a` applies the attributes to the whole matching line (or to a hook's message): [[Triggers]],
  [[Hooks]]. [[/hilite and /nohilite]] and [[/gag and /nogag]] are shortcuts for the most common cases.
* **Partial hilites**: `/def -P` styles only part of a line matched by a regular expression. `-P1BCcyan` styles subexpression 1,
  `-P0u` the whole match, and several parts are separated by `;` as in `-P1B;2Cred`. `-P` implies `-mregexp`. Several matches on
  one line are all styled.
* **Your own output**: `/echo -a` styles a whole message; `/echo -p` reads inline attributes, `@{attrs}` to switch on and `@{n}` to
  switch off (`@@` is a literal `@`): [[/echo]].
* **Lines you add to history**: `/recordline -a` and `-p`: [[/recordline]]. `/recall -a` shows only lines with given attributes.
* **Messages from the client** use `%error_attr`, `%warning_attr` and `%info_attr`; the status line uses `%status_attr` and its own
  field attributes ([[The status line]]); wpmu's alerts use `%alert_attr`.
* Echoes of your own input and commands use `%kecho_attr`, `%mecho_attr`, `%qecho_attr`, `%secho_attr`, `%iecho_attr` and
  `%cecho_attr`: [[Special variables]].

## How attributes combine

When several things style the same line (a trigger, then a partial hilite, then the colours the game sent), the attributes add
up: `B` and `u` together give bold underlined text. Colours are the exception: a new text colour replaces the old text colour, and a
new background replaces the old background. `x` throws away everything before it, and `n` on its own means "no attributes".

`%gag` and `%hilite` switch the gag and display attributes of triggers on and off globally: with `/set gag=off` gag triggers stop
hiding lines (their bodies still run).

## Colours from the game

Colour codes the game sends (ANSI and xterm 256-colour or 24-bit codes) are drawn by both clients, and your attributes are added on
top of them. Triggers always match the text with the codes removed. Both clients interpret the codes themselves; the `%emulation`
variable is accepted but does not change that.

## How each client shows them

* **wpmu** draws the attributes with your terminal's own capabilities. Bold and hilite are drawn bold; italic needs a terminal that
  shows italics. The `color_depth` variable picks true colour, 256 or 16 colours (nearest match) or none: see [[client]]. The bell
  (`b`) rings the terminal bell when `%beep` is on.
* **The WaypointMU Client** draws them in its output window with its theme's palette for the 16 named colours. The bell attribute
  shows a desktop notification, unless the line is in the world in front and the window has the focus.

## Compatibility

The letters, colour names and numbers are TinyFugue-compatible, with these differences: flash (`f`) and dim (`d`) are accepted but
have no effect; italic (`i`) is drawn. As in TinyFugue, `-PL` and `-PR` (before and after the match) are rejected with "trigger has
only N subexpressions". Values in variables are plain text: functions that build attributed strings return the text without its
attributes ([[Attribute functions]]).

## See also

[[Attribute functions]], [[Triggers]], [[/def]], [[/echo]], [[/hilite and /nohilite]], [[/gag and /nogag]], [[Special variables]]
