---
title: /substitute
topics: /substitute
section: Commands
order: 100
---
# /substitute

Used inside a trigger, replaces the line that matched with different text before you see it. Use it to shorten wordy messages, tidy up
a game's formatting, or colour a line in a way a plain attribute cannot.

## Usage

```
/substitute [-aattrs] [-p] text
```

## Options

| Option | Meaning |
|---|---|
| `-aattrs` | display attributes for the new line, such as `-aB` or `-aCcyan` |
| `-p` | read `@{...}` attribute codes in the text |
| `--` | end of options, for text that starts with `-` |

## Examples

Shorten tells, and let a lower-priority trigger see the new text:

```
/def -F -p5 -mregexp -t'^(\w+) tells you: (.*)$' shorttell = \
  /substitute -aB %P1> %P2
/def -p1 -t'*> *' seen = /echo lower trigger saw: %*
/trigger Bob tells you: are you there?
```

```
lower trigger saw: Bob> are you there?
```

When the real line arrives, you see `Bob> are you there?` in bold instead of the original.

Colour only part of a line:

```
/def -mregexp -t'^You have (\d+) gold' goldline = \
  /substitute -p You have @{BCyellow}%P1@{n} gold
```

## Details

* `/substitute` only works while a trigger is running; anywhere else it prints `% substitute: not called from trigger`.
* The new text takes the place of the original line: it is what you see, and what later triggers see.
* Triggers that match the line after this one (lower priority, when this trigger is fall-through) see the new text. Make the trigger
  `-F` if others should still get a chance.
* `substitute(text [, attrs [, inline]])` does the same as a function.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[Triggers]], [[/def]], [[/echo]], [[Display attributes and colours]], [[Priority and fall-through]]
