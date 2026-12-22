---
title: Screen-reader mode
topics: reader, reader mode, screen reader, screenreader, reader_bar, reader_collapse, reader_filter, reader_announce, /status, /room, /vitals, /bar, /newest, /activity, /raw, /readwidget, /announce, speech filter
section: Start here
order: 62
only: tui
---
# Screen-reader mode

Screen-reader mode changes how wpmu presents the game, never what a game must send. Everything in it is opt-in: with it off, wpmu looks and behaves as before.

## Turning it on

```
wpmu -s                      (or --reader, --reader=on|off|auto)
/set screenreader=on|off|auto
WPMU_SCREENREADER=on          (environment)
```

In `~/.wpmurc` put `/set screenreader=on`. The order is: a `/set` typed after the start, the command line, the startup files, the environment. `auto` (the default) turns it on only when the environment names a reader (`SCREENREADER=1`, `SCREEN_READER=1`, or `EMACSPEAK_DIR` set); wpmu never guesses a reader from the terminal.

## What changes

- Game output is written as plain lines, in order, and only ever appended: no redraw, no clearing, no cursor jumping, no colours or blinking. A long line is written whole and the terminal wraps it. Lines that are only decoration (rules, frames, box drawing) are left out; the stored line is not changed.
- The input line is one row at the bottom. A typed character writes that character; a delete moves back and erases; the whole row is written again only when game text arrives above it.
- No panels, widgets, status line, hint bar, busy animation or mouse.
- Notices are plain lines: activity in another world (once until you visit it), a change of who controls a relay session, a changed setting.
- When the game turns echo off (a password), wpmu says "Typing is hidden now. Nothing you type is shown, and none of it is kept in history or logs.", says "Sent." when you press Enter, and "Typing is shown again." afterwards. Nothing typed while echo is off is shown, put in the history, in `/recall` or in a log.
- The game is told "screen reader" (MTTS bit 64) by the connection this client opens, and, when the game has negotiated NEW-ENVIRON, by an unsolicited INFO when you change the setting. Nothing else about you or your reader is sent.

## Commands

| Command | Says |
|---|---|
| `/status` | the world, whether it is connected and for how long, the relay and who controls the session, unread lines in other worlds |
| `/last [N]` | the last N lines from the game (default 1); see below |
| `/room` | the room (GMCP Room.Info: name, area, exits), or "not provided by this game" |
| `/vitals` | GMCP Char.Vitals as "name value" pairs, or "not provided by this game" |
| `/newest` | the newest line from the game, as you are given it |
| `/activity` | the new lines waiting in every world: "Activity: Trek 12 new lines; Home none; Cave here." |
| `/raw [N]` | the last N lines (default 1) exactly as the game sent them, then what they were read as and which rules changed them (the ids T0-n and T1-n of the speech filter) |
| `/readwidget [NAME]` | what the status line and a game's widgets show now, one line each; with a name, just that one; `/readwidget list` names them |
| `/announce [NAME polite\|assertive\|off]` | which widget says so when it changes (below) |
| `/bar` | the command bar line again |

## Keys

These keys are bound only while screen-reader mode is on, and only if you have not given them a meaning yourself (a `key_f2` macro of your own wins):

| Key | Runs |
|---|---|
| F2 | `/status` |
| F3 | `/last` |
| F4 | `/room` |
| F5 | `/vitals` |
| Ctrl+F6 | `/readwidget` |

A terminal may not send every one of these (Terminal.app sends no Ctrl+F6); each is a command, so typing it always works. Your own keys: `/def -q key_f2 = /status` and so on, as for any key.

`/last` is also a TinyFugue command, the last word of a list ([[/first, /last, /nth and /rest]]). Typed by you with no words or with one number, it reads back the lines; with anything else, or from a script, it is the TinyFugue command. These commands work with reader mode off too.

## Settings

- `/set reader_bar=on|once|off`: the command bar names the commands as a line: `Commands: Status: /status (F2)   Last: /last (F3) ...`. `once` (the default) prints it when reader mode starts; `on` prints it at each connect and world switch; `off` never. `/bar` prints it any time.
- `/set reader_collapse=on|off`: a line that repeats the one before is held back and counted: "(the line above repeated 3 more times)". Default off.
- `/set reader_filter=off|plain|summary`: how much of a line is rewritten for you. The stored line is never changed, `/raw` shows the original, and letters and digits are never dropped. `plain` (the default) takes the decoration out: control codes and invisible characters, lines of only decoration (rules, frames, `+---+`), a title framed by decoration (`=====< Deck 1 >=====` becomes `Deck 1`), pipe and box edges (`| Sword | 12 |` becomes `Sword, 12`), runs of four or more `-` `=` `*` inside a line, alignment spaces (read as a comma), bracketed bars, spinner frames and markup tags. `summary` adds: a bar after a label as a percentage (`HP [#####-----]` becomes `HP 50 percent`), `->` and `<-` as "to" and "from", exit legends spelled out (`[Exits: n s u]`), `-=-=-` rulers, and counts repeated lines (as `reader_collapse`). `off` removes only control codes.
- `/set reader_announce=NAME=polite NAME=assertive`: widgets that speak up when they change; set it with `/announce`.

## Widgets

A reader gets no drawn panels or widgets. `/readwidget` (Ctrl+F6) says what the status line and a game's GMCP+ widgets show: the status line as one line of "name value" pairs, then each widget as "Name: value". A reader mode has no focus on screen, so with no name it reads them all; give a name (or its first letters) for one: `/readwidget hp`.

Nothing speaks up on its own. `/announce NAME polite` says a widget's new value as one line when it changes, at most once every 2 seconds; `assertive` says it at once and starts it with "Alert."; `off` stops it. `/announce` alone lists what is marked. (A game's own announce marks on a widget are not yet read by wpmu.)

## Dialogs

A drawn window cannot be followed by a reader, so in reader mode a window is never opened; the command says what to type instead:

- `/listworlds -g` prints the world list and the commands to add and connect; `/addworld` with no arguments prints how to add a world.
- `/emoji pick`: `/emoji WORDS` searches by name and prints; `:shortcode:` on the input line sends one.
- `/devtools` and its panels: `/devtools eval`, `export` and `record` work as text.
- `/winnav menu`: use `/winnav list` and `/readwidget`.
- `/widget` with no arguments: `/widget list`, `add`, `remove`.
- Any other window a script opens with `/wpmu_dialog` is refused with a pointer here.
- A question a package or a game asks is printed as a line with the answer to type (`/package yes` or `/package no`). `/relay pair` and `/relayadmin` are text already.
