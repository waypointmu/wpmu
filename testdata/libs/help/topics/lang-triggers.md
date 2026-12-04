---
title: Triggers
topics: triggers, trigger matching
section: Scripting language
order: 100
---
# Triggers

A trigger is a macro that runs by itself when a line from the game matches its pattern. Triggers are how your scripts react to the world:
answer a question, track your hit points, hide spam, colour tells, or send a command when something happens.

You make one with `/def -t'pattern'`:

```
/def -t'You hit *' hitmsg = /echo You landed a blow!
```

Every line the game sends is checked against every trigger. When the pattern matches, the macro's body runs, and any display attributes it
has (a gag, a highlight, a colour) are applied to the line before you see it.

## Trying a trigger without a game

`/trigger text` behaves as if `text` had just arrived from the game. It is the quickest way to test a pattern:

```
/def -t'You hit *' hitmsg = /echo hit: [%1] [%2] [%*] [%#]
/trigger You hit the orc
```

```
hit: [You] [hit] [You hit the orc] [4]
```

`/trigger -n text` lists the macros that would run without running them, and `/trigger -l text` shows their full definitions. See
[[/trigger]].

## What the body receives

The body runs as if the macro had been called with the whole line as its arguments:

| In the body | Value |
|---|---|
| `%*` | the whole line |
| `%1`, `%2` ... | the words of the line (split on spaces), whatever the pattern was |
| `%-1` | every word except the first; `%L1` is the last word |
| `%#` | the number of words |
| `%0` | the name of the macro |
| `%P0` | regexp triggers: the part of the line that matched |
| `%P1`, `%P2` ... | regexp triggers: the text of each `(...)` group |
| `%PL`, `%PR` | regexp triggers: the text left and right of the match |

A `*` in a glob pattern is not captured: `%1` is always the first word of the line, not "what the first star matched". When you want a
piece of the line, use a regexp with a group:

```
/def -mregexp -t'^(\w+) tells you: (.*)$' tellrx = \
  /echo from=%P1 msg=%P2
/trigger Bob tells you: hello there
```

```
from=Bob msg=hello there
```

Inside an expression, write the captures as `{P1}` rather than `%P1`. [[Substitution]] explains every `%` form.

## Options that matter for triggers

These are `/def` options (see [[/def]] for all of them):

| Option | Meaning |
|---|---|
| `-t'pattern'` | the pattern lines are matched against |
| `-m style` | the pattern style: `glob` (the default), `regexp`, `simple` or `substr` |
| `-p number` | the priority: higher is tried first (default 1) |
| `-F` | fall-through: let lower-priority triggers match too |
| `-c percent` | run only this percentage of the time |
| `-E'expr'` | only consider the trigger while the expression is true |
| `-n count` | delete the trigger after it has run `count` times |
| `-1` | the same as `-n1` |
| `-w world` | only match lines from that world (`-w` alone: the current world) |
| `-T type` | only match lines from worlds whose type matches this glob |
| `-a attrs` | display attributes for the matched line: `-ag` gags it, `-ah` highlights it |
| `-P part attrs` | attributes for part of a regexp match, such as `-P1Cred` |
| `-A attrs` | only match a line that already has exactly these attributes |
| `-q` | quiet: do not count this trigger in the number `/trigger` returns |
| `-i` | invisible: not echoed when `%mecho` is `on` (only when it is `all`) |

## Patterns and priority

The pattern style decides how the text is compared: a glob must match the whole line and ignores case, a regexp can match anywhere, and so
on. [[Patterns]] covers all four styles.

When several triggers match the same line, the highest priority wins and the others do not run, unless they are fall-through (`-F`).
Between equal priorities the choice is random. [[Priority and fall-through]] explains the rules in full.

## Running a limited number of times

`-n count` makes a trigger disappear after it has run that many times:

```
/def -n2 -t'ping' twice = /echo pong
/trigger ping
/trigger ping
/trigger ping
/test echo(ismacro("twice"))
```

```
pong
pong
0
```

`-n0` (the default) keeps it forever.

## Conditions

`-E` adds a test that is checked before the pattern. While the expression is false, the trigger is not considered at all, so it does not
block lower-priority triggers either:

```
/def -E'afk' -t'* says, *' afkreply = /echo I am away
/set afk=0
/trigger Ann says, hi
/set afk=1
/trigger Ann says, hi
```

```
I am away
```

The condition runs for every incoming line, so keep it to a cheap variable test. It cannot see `%1` or `%P1`: those exist only once the
trigger has been chosen.

## Chance

`-c percent` runs a matching trigger only that percentage of the time. A trigger that loses the roll still counts as the match, so it
still blocks lower priorities. `-c0` turns the trigger off completely: it is skipped as if it did not exist.

## Gags, highlights and colours

A trigger does not need a body. With only attributes it changes how the line is shown:

```
/def -ag -t'* has connected.' hide_connects
/def -ah -t'* tells you: *' show_tells
/def -mregexp -P1Cred -t'HP: (\d+)' red_hp
```

[[/gag and /nogag]] and [[/hilite and /nohilite]] are shortcuts for the first two, and [[Display attributes and colours]] lists every
attribute. `-A` lets one trigger react to the attributes another has set:

```
/def -p9 -F -aB -t'*dragon*' mark_dragon
/def -p1 -A'B' -t'*' sawbold = /echo bold line seen: %*
/trigger A red dragon lands.
/trigger A sparrow lands.
```

```
bold line seen: A red dragon lands.
```

A trigger can also change the text of the line itself with [[/substitute]].

## What the game's lines look like to a trigger

* Triggers see the visible text only: colour codes and other display codes from the game are removed first, so `*tells you*` matches a
  coloured tell too.
* Only complete lines are matched. A prompt (text with no end of line, such as `Password:` or `HP: 30>`) does not fire triggers; it fires
  the `PROMPT` hook instead. See [[Prompts]] and [[Hooks]].
* The pattern is taken literally: `/def -t'%{target} arrives'` waits for the text `%{target} arrives`, not for the value of the variable.
  To build a pattern from a variable, define the trigger from inside another macro, where the body is substituted first.
* Trigger bodies run before the line is displayed, so anything a trigger echoes appears just above the line that caused it.
* Lines from a world are matched against global triggers and that world's own (`-w`) triggers, merged by priority.

## Turning triggers off

| Variable | Effect |
|---|---|
| `%borg` | when `off`, no trigger bodies run |
| `%gag` | when `off`, gag attributes are ignored |
| `%hilite` | when `off`, other display attributes are ignored |
| `%max_trig` | the most triggers allowed in about ten seconds (default 1000); going over turns `%borg` off and tells you |
| `%mecho` | `on` echoes each trigger as it runs (except `-i` ones); `all` echoes them all |
| `%matching` | the default pattern style for new triggers |

`%max_trig` protects you from a trigger that sends a command whose reply fires the same trigger again, forever.

## Lua and JavaScript

Triggers written in the scripting language run first. Then the line is offered to triggers made in Lua or JavaScript (see
[[Lua scripting]] and [[JavaScript scripting]]).

## A worked example

Track your health from a status line and warn when it gets low:

```
/def -mregexp -t'^HP: (\d+)/(\d+)' hpbar = \
  /set hp=%P1%; \
  /if ({P1} * 4 < {P2}) /echo LOW HEALTH: %P1 of %P2%; /endif
/trigger HP: 80/100
/trigger HP: 20/100
/test echo(strcat("hp is ", hp))
```

```
LOW HEALTH: 20 of 100
hp is 20
```

## Common mistakes

* A glob must match the whole line: `-t'orc'` matches only a line that is exactly `orc`. Write `-t'*orc*'`, or use `-msubstr`.
* A regexp matches anywhere: `-mregexp -t'orc'` also fires on "forced". Anchor it with `^` and `$`, or use `\b`.
* Two plain triggers at the same priority on the same line: only one of them runs, chosen at random.
* A trigger that sends text which comes back and matches it again loops until `%max_trig` stops it. Use `-n1`, a condition, or a more
  exact pattern.

## Compatibility

TinyFugue-compatible. Lua and JavaScript triggers are WaypointMU additions.

## See also

[[/def]], [[/trigger]], [[/trig and its shortcuts]], [[Patterns]], [[Priority and fall-through]], [[Hooks]], [[Substitution]],
[[Matching and evaluation functions]], [[Debugging scripts]]
