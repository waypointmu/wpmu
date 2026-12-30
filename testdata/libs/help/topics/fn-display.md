---
title: Screen and status functions
topics: display functions, columns(), lines(), winlines(), morepaused(), morescroll(), moresize(), status_fields(), status_width(), isatty(), term_width(), term_height(), prompt()
section: Functions
order: 90
---
# Screen and status functions

These functions tell a script how big the screen is, whether the pager is holding text back, and how the status line is laid out,
and they let a script scroll the output or set the prompt. They are useful for drawing tables that fit the screen and for key
bindings that page through output. [[Screen, paging and scrolling]] and [[The status line]] describe what they measure.

The example output on this page comes from a plain 80 by 24 screen with nothing held back.

## columns() and lines()

`columns()` returns the width of the screen in characters and `lines()` its height in lines, counting the status line and input
line. In wpmu they are the size of the terminal; in the WaypointMU Client they are the size of the output area in characters. The
`RESIZE` hook tells you when they change, so do not keep a copy for long (see [[Hooks]]).

```
/echo $[columns()] by $[lines()]
/echo [$[strrep("-", columns() / 8)]]
```

Output:

```
80 by 24
[----------]
```

## winlines()

`winlines()` returns the number of lines in the output window: the screen less the input line and the status area. A page of
scrolling is usually `winlines() - 1`.

```
/echo window $[winlines()], page $[winlines() - 1]
```

Output:

```
window 23, page 22
```

## term_width() and term_height()

`term_width()` and `term_height()` return the size of the terminal, for a script that sizes its panels or canvases to fit. They
are wpmu's; the WaypointMU Client does not have them. Use `columns()` and `lines()` in scripts that run in both clients.

## morepaused()

`morepaused()` returns 1 when output is paused at a "More" prompt and 0 when it is flowing. `morepaused(world)` asks about a named
world.

## moresize()

`moresize()` returns how many lines are held back below the bottom of the output window. `moresize(flags)` narrows the count: `n`
counts only lines you have never seen, `l` only lines that match the current `/limit`, and `a` also counts lines marked as not
worth noticing. `moresize(flags, world)` asks about a named world. An unknown flag prints an error. A count of 0 does not mean the
output is not paused: use `morepaused()` for that.

```
/echo paused: $[morepaused()] held: $[moresize()]
/echo unseen: $[moresize("n")]
```

Output:

```
paused: 0 held: 0
unseen: 0
```

## morescroll()

`morescroll(n)` scrolls the output window as the paging keys do: forwards `n` lines when `n` is positive (showing held text), or
back into the scrollback when it is negative. It returns how many lines it actually moved.

```
/def -b'^[v' = /test morescroll(-(winlines() - 1))
/def -b'^v' = /test morescroll(winlines() - 1)
```

These bind Escape-v to page up and Ctrl-V to page down, replacing what those keys did. See [[Key bindings in scripts]].

## status_fields()

`status_fields()` returns the fields of the first status row, separated by spaces, in the form the
[[/status_add]] command takes: `name:width:attributes`. `status_fields(row)` returns another row, counting from 0; a row with no
fields gives an empty string.

```
/echo [$[status_fields(1)]]
```

Output:

```
[]
```

On a fresh start row 0 holds the standard fields, beginning `@more:8:rB :1 @world` and ending `kbnum:4 :1 @clock:5`.

## status_width()

`status_width(name)` returns the width in columns of a status field, which helps you line other text up with it. A name that is
not a field prints an error and returns 0.

```
/echo clock: $[status_width("@clock")] world: $[status_width("@world")]
```

Output:

```
clock: 5 world: 21
```

## isatty()

`isatty()` is meant to tell an interactive session from one with no terminal. Neither WaypointMU client reports a terminal to
scripts at present, so it returns 0 in both; do not rely on it.

## prompt()

`prompt(text)` sets the prompt of the current world, as if the game had sent `text` as an unfinished line, and returns 1. It
returns 0 when there is no current world. A `PROMPT` hook is the usual place to call it:

```
/def -h'PROMPT *> ' keep_prompt = /test prompt({*})
```

See [[Prompts]] and the [[/prompt]] command.

## Compatibility

TinyFugue-compatible, except `isatty()` as described. `term_width()` and `term_height()` are additions in wpmu.

## See also

[[Functions]], [[Screen, paging and scrolling]], [[The status line]], [[Input line functions]], [[/limit and /unlimit|/limit]]
