---
title: /cat
topics: /cat
section: Commands
order: 100
---
# /cat

Collects several lines you type and runs them as one command line, for commands too long to type comfortably on one line.

## Usage

```
/cat [%]
```

## Examples

Several commands at once, separated by `%;`:

```
/cat %
/set hp=100
/set mp=50
/echo Stats reset.
.
```

The four lines run as `/set hp=100%;/set mp=50%;/echo Stats reset.`

One long command typed in pieces (the second piece starts with a blank, so the words stay apart):

```
/cat
/echo This line was typed
 in two pieces.
.
```

This prints `This line was typed in two pieces.`

## Details

* `/cat` prints `% Entering cat mode.  Type "." to end.` and then reads the lines you type until a line that is just `.`.
* Without `%` the lines are joined exactly as typed, with nothing added between them. With `%` they are joined with `%;`, the statement separator, so each line becomes its own command.
* The joined line goes into your input history (so Up brings it back) and then runs as if you had typed it.
* Typing `/quit` while collecting does not quit; it reminds you how to finish.
* For sending many lines of text to a game, [[/paste]] is usually the better tool.

## Compatibility

TinyFugue-compatible (a library macro).

## See also

[[/paste]], [[Lines, commands and statements]], [[/input and /grab]]
