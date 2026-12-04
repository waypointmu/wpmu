---
title: /copy
topics: /copy, clipboard, selecting text, mouse selection
section: Commands
order: 100
---
# /copy

Put text on your computer's clipboard from the keyboard: the last lines of the game's output, what you selected with the mouse, or the panel you are in.

## Usage

```
/copy [selection]
/copy lines n
/copy panel
```

## Examples

Copy the last five lines the game sent:

```
/copy lines 5
% Copied 214 characters (pbcopy).
```

## Selecting with the mouse

While wpmu has the mouse, it selects text itself, so you need no extra key: drag to select, double-click for a word, triple-click for a line. The selection stays inside the part of the screen where you started (the game's text, or one panel); lines that were wrapped are copied as one line, without colours or trailing spaces. It is copied to the clipboard when you let go; `/copy` copies it again.

* `/set mouse=auto` (the default) gives wpmu the mouse only while a panel, popup, menu or window mode is on the screen; with only the game's text showing, your terminal selects as usual.
* `/set mouse=on` keeps it always; `/set mouse=off` never takes it, which is also the quick way back to your terminal's own selection.
* With the mouse on, clicks work on panels: tabs, buttons, rows to open, the divider to drag, and the wheel scrolls what is under the pointer.
* To use your terminal's own selection while wpmu has the mouse: hold Fn in Terminal.app, Option in iTerm2, Shift in most other terminals. Inside tmux, tmux owns the mouse (it reaches wpmu only with `set -g mouse on`).

## Details

* The clipboard is reached the most direct way that works: on your own computer the system clipboard (pbcopy on macOS, the clipboard on Windows, wl-copy, xclip or xsel on Linux); over SSH, or when none of those exists, your terminal's clipboard escape (OSC 52, passed through tmux or screen), which `/set clipboard_osc52=off` turns off. `%wpmu_clipboard` says which way was used; `%wpmu_terminal` says which terminal wpmu thinks it is in.
* Pasting is your terminal's job, as always.
* Scripts copy with `wpmu.clipboard.set(text)` in Lua and JavaScript. Your own scripts may; a game's package may not without your consent.

## Compatibility

Not part of TinyFugue.

## See also

[[Moving between panels]], [[/devtools]]
