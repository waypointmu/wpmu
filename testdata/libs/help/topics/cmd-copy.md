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

<!-- tui -->
While wpmu has the mouse, it selects text itself, so you need no extra key: drag to select, double-click for a word, triple-click for a line. The selection stays inside the part of the screen where you started (the game's text, or one panel); lines that were wrapped are copied as one line, without colours or trailing spaces. It is copied to the clipboard when you let go; `/copy` copies it again.

* `/set mouse=auto` (the default) gives wpmu the mouse while a panel, popup, menu or window mode is on the screen. Over the game's text alone it takes the mouse on your own computer when a clipboard program is there, and inside tmux only when tmux's own `mouse` option is on; over SSH without tmux, and in GNU screen, your terminal selects as usual. [[Mouse, copying and tmux]] has the details.
* `/set mouse=on` keeps it always; `/set mouse=off` never takes it, which is also the quick way back to your terminal's own selection.
* With the mouse on, clicks work on panels: tabs, buttons, rows to open, the divider to drag, and the wheel scrolls what is under the pointer.
* To use your terminal's own selection while wpmu has the mouse: hold Fn in Terminal.app, Option in iTerm2, Shift in most other terminals.
* **In tmux.** With tmux's `mouse` off, wpmu leaves the mouse alone over the game's text, so a plain drag and Cmd+C work as in your other tmux windows. With tmux's `mouse` on, wpmu takes the mouse: the wheel scrolls wpmu's history and a drag copies through tmux.
<!-- gui -->
Select text with the mouse in the output and copy it with Edit > Copy (Cmd-C on a Mac, Ctrl-C elsewhere). `/copy`, `/copy selection` and `/copy panel` say so; `/copy lines n` copies the last lines from the keyboard.
<!-- end -->

## Details

<!-- tui -->
* The clipboard is reached the most direct way that works. On your own computer: the system clipboard (pbcopy on macOS, the clipboard on Windows, wl-copy, xclip or xsel on Linux). Inside tmux: tmux itself, with `tmux load-buffer -w`, which puts the text in tmux's paste buffer and passes it on to the clipboard of the terminal you are attached from (tmux 3.2 or later; an older tmux gets the clipboard escape from wpmu). Over SSH, or when none of those exists: your terminal's clipboard escape (OSC 52), which `/set clipboard_osc52=off` turns off. `%wpmu_clipboard` says which way was used; `%wpmu_terminal` says which terminal wpmu thinks it is in.
* Terminal.app has no clipboard escape (OSC 52): over SSH, or in tmux on another computer, select with Fn-drag and copy with Cmd+C.
<!-- gui -->
* The lines are copied as plain text, without colours or trailing spaces, from the world you are looking at.
<!-- end -->
<!-- tui -->
* Pasting is your terminal's job, as always.
<!-- end -->
* Scripts copy with `wpmu.clipboard.set(text)` in Lua and JavaScript. Your own scripts may; a game's package may not without your consent.

## Compatibility

Not part of TinyFugue.

## See also

<!-- tui -->
[[Mouse, copying and tmux]], [[Moving between panels]],
<!-- end -->
[[/devtools]]
