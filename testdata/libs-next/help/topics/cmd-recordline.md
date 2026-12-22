---
title: /recordline
topics: /recordline
section: Commands
order: 100
---
# /recordline

Adds a line to a history without showing it or logging it. Use it to put old text back into a history, or to keep notes that [[/recall]] can find.

## Usage

```
/recordline [-lgi] [-wworld] [-ttime] [-aattrs] [-p] text
```

## Options

| Option | Meaning |
|---|---|
| `-g` | the global history (the default) |
| `-l` | the local history |
| `-i` | the input history (what Up and Down bring back) |
| `-wworld` | that world's history; plain `-w` is the current world's |
| `-ttime` | the line's time, in seconds since 1970 (as `time()` gives), instead of now |
| `-aattrs` | give the line display attributes, for example `-ag` (gagged) |
| `-p` | read `@{attr}` codes in the text; `@@` is a single `@` |

## Examples

```
/recordline -i /connect Cave
/recall -i -q 2
```

```
/connect Cave
```

(The input history ends with an empty entry for the line you are typing, so `/recall -i -q 1` alone would show an empty line.)

Restore a saved input history from a file, one command per line (the lone `-` ends the options, so a line starting with `-` is kept as text):

```
/quote -S /recordline -i - 'input.txt
```

## Details

* The line is always added at the end of the history, even with `-t`; an early time makes `/recall` by time behave oddly.
* With `-p`, codes that would change colours in the middle of a line apply to the whole line, since a history line has one set of attributes.
* A line with the `G` attribute is not recorded at all.
* Only one of `-l`, `-g`, `-i` and `-w` may be given.
* Returns 1 on success.

## Compatibility

TinyFugue-compatible.

## See also

[[/recall]], [[/histsize]], [[History]], [[/quote]], [[Other library files]]
