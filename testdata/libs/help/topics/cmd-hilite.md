---
title: /hilite and /nohilite
topics: /hilite, /highlight, /nohilite, /partial, /hilite_page, /hilite_whisper, /nohilite_page, /nohilite_whisper
section: Commands
order: 100
---
# /hilite and /nohilite

`/hilite` makes lines from the game that match a pattern stand out, so you notice pages, tells or your name. `/partial` highlights only
the matching part of a line. `/nohilite` removes a hilite, or turns hiliting off.

## Usage

```
/hilite pattern [= body]
/hilite
/nohilite pattern
/nohilite
/partial regexp
/hilite_page
/hilite_whisper
/nohilite_page
/nohilite_whisper
```

| Command | What it does |
|---|---|
| `/hilite pattern` | like `/def -p%{hpri} -ah -t'pattern'` (see Details for the one difference): hilite whole lines that match; a body after `=` also runs |
| `/hilite` | turn hiliting on (sets `%hilite` to on) and print `% Hilites enabled.` |
| `/nohilite pattern` | remove the trigger with exactly that pattern whose attributes are a look such as bold or a colour (see Details: not one made by `/hilite`) |
| `/nohilite` | turn every hilite off (sets `%hilite` to off) without removing them, and print `% Hilites disabled.` |
| `/partial regexp` | hilite only the text the regexp matches, wherever it appears in a line |
| `/hilite_page` | hilite the usual page formats of MUCKs and MUSHes ("X pages: ...", "You sense that X is looking for you") |
| `/hilite_whisper` | hilite the usual whisper format |
| `/nohilite_page`, `/nohilite_whisper` | remove those again |

## Examples

```
/hilite *pages you*
/hilite {*} tells you: *
/partial treasure
/list -t'treasure'
```

```
% 753: /def -Fp0 -P0h -t'treasure'
```

The first two hilite whole lines; the third hilites the word "treasure" wherever it appears, and leaves the rest of the line alone.

Hilite pages, then remove those hilites:

```
/hilite_page
/nohilite_page
```

## Details

* "Hilite" is an attribute of its own: how it looks is set by `%hiliteattr`, bold (`B`) unless you change it. For a particular look, use
  `/def` with explicit attributes instead, such as `/def -aBCred -t'*pages you*'` for bold red. See [[Display attributes and colours]].
* The pattern of `/hilite` is everything before any `=`, with no quotes needed, in the current `%matching` style (normally glob).
* The priority is the value of `%hpri` (0 unless you change it with `/hpri`). As with gags, a higher-priority trigger on the same line
  wins unless it is fall-through.
* `/partial` always uses a regexp, at priority `%hpri`, and is fall-through, so it never stops other triggers from matching the line.
* `/hilite` stores the attribute `h` ("hilite", whose look is `%hiliteattr`), while `/def -ah` turns `h` into the look itself
  (`/def -ah` lists as `-aB`). `/nohilite pattern`, `/listhilite`, `/purgehilite` and `/savehilite` select triggers by look
  (`-aurfdhbBC0`), so, exactly as in TinyFugue, they find triggers made with `/def -ah` or `/def -aB` but not those made with
  `/hilite`: `/nohilite` then prints `% No trigger on ...`. Remove a `/hilite` with `/purge -msimple -t'pattern'`, or `/undefn` and its
  number (`/list -msimple -t'pattern'` shows it).
* `/nohilite pattern` compares the pattern as text, so give it exactly as you gave it when you defined the trigger.
* The page and whisper hilites are invisible macros named `~hilite_page1` to `~hilite_page5` and `~hilite_whisper1`; `/list -I` shows
  them.
* `/highlight` is part of the [[TinTin-style commands]]: after `/require tintin.tf` it is another name for `/hilite`.
* `/hilite` returns the new macro's number, or 0.

## Compatibility

TinyFugue-compatible. `/hilite` is a builtin; the others come from the standard library.

## See also

[[/gag and /nogag]], [[/def]], [[Display attributes and colours]], [[/listdef and the other lists]], [[Setting shortcuts]]
