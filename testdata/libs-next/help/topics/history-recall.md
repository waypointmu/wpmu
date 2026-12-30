---
title: History and recall
topics: gtf-history, recall-history, wpmu-history
section: Using the client
order: 30
only: tui
---
# History and recall

wpmu remembers two kinds of history: **what you typed** (input history) and **what each world sent** (output history, one per world, plus one for wpmu's own messages).

## Lines you typed

Up brings back earlier lines, Down later ones, and Ctrl-R searches back for what is before the cursor. Esc p and Esc n search your history for a line that starts like what you have typed so far. `Esc <` and `Esc >` jump to the oldest and newest. A line of the form `^old^new` repeats the last line that contained `old` with `new` in its place. The size of the history is set with `/histsize`. A line typed while the game has turned echo off (a password) is sent but never kept.

## Lines the game sent

`/recall` prints lines back into the window. A number on its own means "the last that many lines":

```
/recall 20                  the last 20 lines from this world
/recall 200 treasure        of the last 200, those that match
/recall -wotherworld 30     another world's history
/recall -i 10               your last 10 input lines
/recall -g 50               everything, all worlds and wpmu messages
```

Recalled lines are shown between a "Recall start" and a "Recall end" marker so you can tell them from new text. They come back in the colours and attributes they were shown with (bold, underline, a trigger's hilite included), as in TinyFugue 5. `-a` with attributes leaves those out: `-aB` without bold, `-aCred` without foreground colours, `-aCbgblack` without background colours, and `-ax` (wpmu) without any, the plain text. Output that does not go to the screen, as in `$(/recall 5)` or ``/quote `/recall 5``, is always plain text. wpmu keeps the attributes of the last 5000 styled lines; an older line is recalled plain. `-t` adds time stamps; `-A`, `-B` and `-C` add context lines around a match. The options and the exact meaning of ranges are in [[/recall]] and [[History]].

## Filtering what you see

`/limit` hides the lines that do not match a pattern, `/unlimit` shows everything again, and `/relimit` applies the limit to new text as well. wpmu redraws the window when you change it. `Esc L` toggles the limit from the keyboard. See [[/limit and /unlimit]].

See also: [[Logging]], [[Getting around]].
