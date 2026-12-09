---
title: Windows and the status line
topics: gtf-windows, gtf-status, panels-screen, wpmu-windows, wpmu-status
section: Using the client
order: 50
only: tui
---
# Windows and the status line

The screen has three parts, from top to bottom, plus optional panels around them.

```
+----------------------------------------+
| output window: the text of the world   |
| in front                               |
|                                        |
+----------------------------------------+
| status line   (world)  More 12   09:21 |
+----------------------------------------+
| input window: what you are typing      |
+----------------------------------------+
```

## The output window

Each world has its own output window and keeps its own text, so switching worlds switches what you see — [[Worlds]]. Long lines are wrapped for you. Wrapping is controlled by the variables `wrap` (on by default), `wrapsize`, `wrapspace` and `wrappunct`; `/set wrap=off` stops it. wpmu follows Unicode line-breaking rules, so wide and combining characters wrap correctly.

Scrolling back is Page Up and Page Down; the view stays where you put it until you type or scroll back to the end. With `/more on` the window pauses at the end of each screenful and the status line shows `More` with the number of lines waiting; Tab shows the next page. `/more off` turns the pager off again; [[/more]] has the rest.

`/visual off` switches to non-visual mode, where wpmu stops drawing the three-part screen and just prints lines in the terminal; `/visual on` returns.

## The input window

Below the status line. It is `isize` lines tall (three by default; Alt-Up, Alt-Down and [[/inputsize]] change it for each world) and holds the line you are typing. The last few lines you entered stay visible above it. A long line wraps inside the window. When the game asks for a password, wpmu hides what you type.

## The status line

The status line is one row, normally with the world name, the pager state (`More`), activity in other worlds, the clock and a few more fields. A dead socket shows as `!name`, and an alert from a background world appears in it for a few seconds — [[Worlds]]. Its contents are a list of fields you can change:

```
/status_add -A@world hp:4     add a field showing the variable hp
/status_edit name ...         change one
/status_rm hp                 remove one
/status_clear -r0             remove all the fields of row 0
/status_defaults              put the standard ones back
```

`status_height` sets how many rows it uses. [[The status line]] and [[/status_add and the status commands]] describe the field syntax.

## Panels

On top of this, wpmu can draw **panels** (sidebars, top and bottom bars) around the output window. They are off until you define them, and then they are driven by data the game sends or by your own variables. See [[Panels and layouts]]. When a game uses the console protocol, wpmu can replace the output area with a console screen: [[CMCP console protocol]].

The mouse wheel scrolls the history while wpmu has the mouse, and the wheel over a console screen scrolls what is under it; see [[Mouse, copying and tmux]] and [[CMCP settings]].
