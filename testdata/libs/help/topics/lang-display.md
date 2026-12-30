---
title: Screen, paging and scrolling
topics: visual, visual mode, nonvisual, non-visual, screen, mode, scroll, scrolling, scrollback, pager, --more--, more prompt, windows, window, virtual window, virtual windows, expnonvis, expnonvisusal, experimental non-visual mode
section: Scripting language
order: 180
---
# Screen, paging and scrolling

How text reaches your eyes depends on the client. wpmu runs in a terminal and draws a TinyFugue-style screen, which a set of
variables controls. The WaypointMU Client has a window with its own scrollback, so most of those variables do nothing there. This
page says what each one does in each client; [[client]] describes your client's screen in full.

## wpmu: visual and non-visual mode

In **visual mode** (`%visual` on, the normal case) wpmu divides the terminal into three parts:

```
+------------------------------------------+
| output window                            |
|                                          |
+------------------------------------------+
| status line                              |
+------------------------------------------+
| input window (%isize rows)               |
+------------------------------------------+
```

wpmu turns visual mode on at start-up when it runs in a terminal. `/visual off` (or `/set visual=off`) switches to **non-visual
mode**: output scrolls up the terminal like an ordinary program's, the line you type stays on the last row, and there is no status
line. `/visual on` brings the screen back. A terminal too small for the three parts refuses visual mode with
`Screen is too small for visual mode.`

| variable | default | in wpmu |
|---|---|---|
| `visual` | off, turned on at start-up | the three-part screen |
| `isize` | 3 | rows of the input window; shrunk if the screen is too small |
| `status_height` | 1 | 0 hides the status line; wpmu draws at most one row ([[The status line]]) |
| `wrap` | on | break long lines at a space; off breaks them exactly at the edge |
| `wrapsize` | the terminal width less one | the width lines are wrapped to |
| `wrapspace` | 4 | how far continuation lines of a wrapped line are indented |
| `more` | off | pause output at each screenful (see below) |
| `virtscreen` | on | each world keeps its own output window |
| `textdiv`, `textdiv_str` | on, `=====` | put a divider before the text that arrived while a world was in the background; `off` or `clear` leaves it out |
| `beep` | on | let `/beep` and the `b` attribute ring the terminal bell |

wpmu wraps lines with Unicode's line-breaking rules, so wide and combining characters wrap correctly; `%wrappunct` is not used.
`%scroll`, `%cleardone`, `%clearfull`, `%sidescroll` and `%expnonvis` are accepted for old scripts and change nothing.

## Worlds and screens

With `%virtscreen` on, every world has its own output window: switching worlds ([[/fg and /bg]]) switches what you see, and a
world's text waits in its window while it is in the background. When you come back, the `%textdiv_str` divider marks where the
unseen text starts. With `%virtscreen` off all worlds share one window and wpmu prints `---- World name ----` when you switch.

There are no other windows in the scripting language. Lua's Mudlet windows and the console protocol draw extra areas in both

## The pager

`/more on` (or `/set more=on`) makes wpmu stop after each screenful of new text. The output window holds the rest, the status line's
`@more` field shows `More` and how many lines are waiting, and the MORE hook runs ([[Hooks]]). Then:

| key | does |
|---|---|
| Tab | show the next screenful (`/dokey page`) |
| Esc h | half a screenful (`/dokey_hpage`) |
| Esc Ctrl-N | one more line (`/dokey line`) |
| Esc j | throw away what is waiting and jump to the newest text (`/dokey flush`) |

`/more off` lets everything through again. `/dokey pause` pauses now, even with the pager off (Ctrl-S after `/require kb-tf.tf`). These keys are bindings you can change: [[Key bindings in scripts]].

## Scrolling back

wpmu keeps the last 20,000 lines of each world's window. Page Up and Page Down scroll it a screenful at a time, Esc Ctrl-P and Esc
Ctrl-N a line. While you are scrolled back, new text does not move the view; the status line shows how much is below. Scrolling
back to the bottom (or Esc j) returns to live output. Ctrl-L redraws the screen and Esc Ctrl-L clears the output window. Searching
and filtering use history: [[History]], [[/limit and /unlimit]].

## Functions

| function | wpmu | the WaypointMU Client |
|---|---|---|
| `columns()`, `lines()` | the terminal's size | the output area's size in characters |
| `winlines()` | rows of the output window | the output area's rows less two |
| `morepaused()` | 1 while the pager or scrolling holds text | always 0 |
| `moresize()` | lines waiting below the view | always 0 |
| `morescroll(n)` | scroll by n lines (negative: back) and return how far it moved | does nothing, returns 0 |

The RESIZE hook runs when the size changes. See [[Screen and status functions]].

## The WaypointMU Client

The WaypointMU Client has no visual mode: it is always a window with the output, a status bar and an input box. Its output window
keeps the whole session's text and has a search. When you scroll up, live output pauses so the text you are reading stays put, and
the status bar shows `--More--` with the number of lines that arrived; End (or the jump button) returns to live output. That pause
is the window's own and is set in its preferences ("Pause output when scrolled up"), not with `%more`.

**Wrapping.** The window wraps long lines at its width. `%wrap`, `%wrapsize` and `%wrapspace` change that: `/wrap off` stops wrapping
(the pane scrolls sideways), `/wrap 80` wraps at 80 columns and turns wrapping on, `/wrapspace 2` sets how far continuation lines are
indented. The starting column is the preference "Wrap long lines at" (80 by default; 0 is the window's width); the commands change it
for the session. `%wrapsize` is also the width the game is told through NAWS (a table or `+who` it formats for you stays
within it): [[The width the game is told (NAWS)]].

**`/more on`** is TinyFugue's pager. Output follows the bottom until a screenful of new text has arrived, then holds: the page that
filled the screen stays in view and the status bar and a button at the bottom of the output show `--More-- (N)`, N being the lines
waiting. PageDown, Space or Tab (with an empty input line), or a click on the button, show the next screenful; End, sending a line,
or scrolling to the bottom catch up and follow again. `/more off` (the default) lets everything through and the window follows the
bottom as usual. `%more` is for the whole window, not per world. `morepaused()`, `moresize()` and `morescroll()` still answer 0 and
the MORE hook does not run.

`%visual`, `%isize`, `%virtscreen`, `%textdiv`, `%wrappunct` and the other screen variables can be set but do not change the window.
Each world is a tab with its own output. The window scrolls with its own keys and the mouse: [[keys]].

## Compatibility

Visual and non-visual mode, the pager, `%isize`, `%wrap` and `%virtscreen` behave as in TinyFugue in wpmu. wpmu's wrapping follows
Unicode rules rather than `%wrappunct`, and it ignores the screen variables listed above. The WaypointMU Client replaces the screen
with its window, which follows `%wrap`, `%wrapsize`, `%wrapspace` and `%more` as described above.

## See also

[[The status line]], [[Setting shortcuts]], [[Key bindings in scripts]], [[Screen and status functions]], [[History]], [[client]]
