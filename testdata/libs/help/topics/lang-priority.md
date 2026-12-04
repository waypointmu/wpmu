---
title: Priority and fall-through
topics: priorities, priority, priority rules, fallthru, fall-thru, selection
section: Scripting language
order: 120
---
# Priority and fall-through

Often more than one trigger matches the same line: a general "someone tells you something" trigger and a special one for tells from your
friend, a gag and a highlight, a logger and a responder. Priority and fall-through decide which of them run. The same rules apply to hooks
when several match one event.

## The rules

1. Matching macros are tried from the highest priority (`-p`) down. The default priority is 1; a negative `-p` counts as the default.
2. Every matching **fall-through** macro (`/def -F`) runs, and the search goes on.
3. The first matching macro that is **not** fall-through sets the stopping point: no macro with a lower priority runs.
4. If several non-fall-through macros match at that same priority, exactly **one** of them is chosen at random.

In everyday terms: the best match wins, observers marked `-F` always get to see the line, and two equal plain matches are a coin toss.

```
/def -p10 -F -t'* tells you: *' logtell = /echo [log] %*
/def -p5 -t'Bob tells you: *' bobtell = /echo [bob] special
/def -p1 -t'* tells you: *' anytell = /echo [any] ordinary
/trigger Bob tells you: hi
/trigger Ann tells you: hi
```

```
[log] Bob tells you: hi
[bob] special
[log] Ann tells you: hi
[any] ordinary
```

For Bob's tell, `bobtell` at priority 5 is the stopping point, so `anytell` does not run. Ann's tell does not match `bobtell`, so the search
reaches `anytell`. The fall-through logger runs for both.

## Seeing the decision

`/trigger -n text` shows which macros would run and which would be passed over, without running anything:

```
/trigger -n Bob tells you: hi
```

```
% All of the following macros would be applied:
% F         10 logtell
% One of the following macros would also be applied:
%            5 bobtell
% The following matching macros would not be applied:
%            1 anytell
% Text would have triggered 2 macros.
```

`F` marks a fall-through macro. `/trigger -l` prints full definitions instead of names, and `/trigger -h event args` does the same for a
hook. See [[/trigger]].

## Order of running

Fall-through macros run in priority order, highest first; the chosen non-fall-through macro runs after them. Within one priority,
fall-through macros come before plain ones, and newer macros before older ones.

For triggers, all of this happens before the line is shown, so the display attributes of every macro that ran (a fall-through highlight
and the winner's colour, say) are combined on the line. For hooks, the chosen macros all run after the event's own message (such as the connection notice) has been shown.

## Gags and highlights have priority 0

`/gag` and `/hilite` create macros at the priority in `%gpri` and `%hpri`, which are 0 unless you change them. That is lower than an
ordinary trigger, so a plain trigger on the same line stops the gag:

```
/gag *spam*
/def -t'*spam*' sp = /echo trigger ran
/trigger -n some spam here
```

```
% One of the following macros would be applied:
%            1 sp
% The following matching macros would not be applied:
%            0 #751
% Text would have triggered 1 macro.
```

(`#751` is the gag: a macro without a name is shown by its number, which will differ for you.) The fixes: give the gag a higher priority (`/set gpri=5` before `/gag`, or `/def -p5 -ag -t'...'`), or make the other trigger
fall-through with `-F`. `/partial` highlights are fall-through already.

## Conditions and chance

* A macro whose `-E` condition is false is skipped entirely: it neither runs nor stops lower priorities.
* A `-c percent` macro that matches still sets the stopping point even when its roll fails. In this pair, `tails` never runs, and `heads`
  runs half the time:

```
/def -p3 -c50 -t'coin*' heads = /echo heads
/def -p1 -t'coin*' tails = /echo tails
```

  To get "heads or tails", make `heads` fall-through, or put both at the same priority and let the random choice decide.
* `-c0` disables the macro altogether.

## World macros

Global macros and the macros of the world the line came from (`/def -w`) are merged into one list by priority. A world's macro does not
automatically beat a global one: give it a higher priority if it should.

## Patterns for a priority scheme

A simple convention keeps large scripts predictable:

| Priority | Use |
|---|---|
| 100 and up, `-F` | loggers, counters, anything that only watches |
| 10 to 50 | special cases that must beat the general rule |
| 1 | ordinary triggers |
| 0 | gags and highlights, unless they must win |

## Compatibility

TinyFugue-compatible.

## See also

[[Triggers]], [[Hooks]], [[Patterns]], [[/def]], [[/trigger]], [[/gag and /nogag]], [[/hilite and /nohilite]]
