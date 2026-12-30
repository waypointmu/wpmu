---
title: Getting around
topics: getting-around, navigation
section: Start here
order: 50
only: tui
---
# Getting around

This page is the short version: typing, moving through output and switching worlds. [[Key bindings]] has the longer list.

## Typing

Whatever you type goes to the game when you press Enter, unless it starts with `/`, in which case wpmu treats it as one of its own commands (`/connect`, `/help`, `/quit` ...). To send a line that really starts with a slash, begin it with `//`. wpmu shows the lines you entered above the input line, in the input window, so you can see what you just sent.

The input line is edited like most terminal programs:

| key | does |
|---|---|
| Left, Right, Ctrl-A, Ctrl-E | move; Ctrl-A is the start of the line, Ctrl-E the end |
| Ctrl-Left, Ctrl-Right, Esc b, Esc f | move by a word |
| Backspace, Delete, Ctrl-D | delete a character |
| Ctrl-K | delete to the end of the line |
| Ctrl-U | delete to the start of the line |
| Ctrl-W | delete the word before the cursor |
| Up, Down | earlier and later lines you typed |
| Ctrl-R | search back through them |
| Esc p, Esc n | search your history for lines starting like what you have typed |
| Ctrl-L | redraw the screen |
| Alt-Up, Alt-Down | make the input window taller or shorter ([[/inputsize]]) |

## Output and scrollback

New text appears at the bottom of the output window. **Page Up** and **Page Down** move back and forward through what the window remembers, and so does the mouse wheel while wpmu has the mouse (three lines a notch; over a panel the wheel scrolls that panel). Esc h scrolls half a page. Where you scrolled to stays there while new text arrives, with the pager off too; typing, or scrolling back down to the end, returns to the newest text. While wpmu has the mouse, dragging selects text and copies it. When wpmu takes the mouse, and how copying works inside tmux, is in [[Mouse, copying and tmux]].

wpmu can also stop the output at the end of a screenful so you do not miss anything. This is the "more" pager. It is off until you turn it on with `/more on` (or `/set more=on`). While it is on, new text that does not fit is held and the status line shows `More` and how many lines are waiting. **Tab** shows the next page, and Esc j throws the held text away. See [[Windows and the status line]].

## Several worlds

Every connection has its own output window. Esc `{` and Esc `}` switch to the previous and next world, Alt-1 to Alt-9 choose one; `/fg name` brings one to the front by name, and `/listsockets` lists them. The status line shows the name of the world in front. More in [[Worlds]] and [[/fg and /bg]].

## Leaving

`/quit` leaves wpmu and closes your connections. To get your shell back and keep everything running, use `/detach`, and `wpmu -r` to return ([[/detach and wpmu -r]]). If you want to replace wpmu with a newer copy and keep the connections open, see [[Restarting without dropping connections]]. Closing the terminal window does the same as `/detach`. To reach your connections from other devices, see [[Remote relay]].

## Getting help

`/help` shows a short contents page, `/help topics` lists the topics, `/help commands` the commands, and F1 is `/help` too. `/help <command>` shows a command's page (`/help def`, `/help recall`; a long page goes on in `/help def2`), and a word that is not a topic name is searched for in all the topics. See [[Using the help]].
