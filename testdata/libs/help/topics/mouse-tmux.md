---
title: Mouse, copying and tmux
topics: mouse, tmux, copying in tmux, mouse wheel
section: Start here
order: 55
only: tui
---
# Mouse, copying and tmux

wpmu draws its own screen, so your terminal's scrollback does not hold the game's text: to scroll it with the mouse wheel, wpmu has to take the mouse from the terminal. While wpmu has the mouse a plain drag is wpmu's own selection (copied when you let go), not the terminal's. `/set mouse` decides when wpmu takes it.

## When wpmu takes the mouse

| `mouse` | while panels, popups or console screens are up | over the game's text alone |
|---|---|---|
| `auto` (default) | yes | see below |
| `on` | yes | yes |

`mouse=auto` never takes the mouse in GNU screen; `/set mouse=on` forces it there. For everything else about tmux and screen, see [[Running in tmux or screen]].
| `off` | no | no |

With `auto`, over the game's text alone wpmu takes the mouse only where that costs you nothing:

* **On your own computer** (not over SSH, not in tmux or screen): yes, when a clipboard program is there (pbcopy on macOS, wl-copy, xclip or xsel on Linux, the Windows clipboard). The wheel scrolls the history and a drag copies straight to your clipboard.
* **Inside tmux**: only when tmux's own `mouse` option is on. With tmux's mouse off you select with your terminal in every tmux window (a plain drag, then Cmd+C on a Mac), and wpmu leaves that alone. With tmux's mouse on a plain drag belongs to tmux anyway, so wpmu takes it: the wheel scrolls wpmu's history and a drag copies through tmux. wpmu asks tmux again every few seconds, so turning tmux's mouse on or off takes effect without restarting.
* **Over SSH without tmux**, and inside GNU screen: never. wpmu could reach your computer's clipboard only with the terminal's clipboard escape (OSC 52), which Terminal.app does not support and iTerm2 refuses until you allow it.

Whenever wpmu has the mouse you can still use the terminal's own selection: hold Option while dragging in iTerm2, Fn in Terminal.app, Shift in most other terminals.

## Copying inside tmux

A copy wpmu makes (a drag while it has the mouse, or [[/copy]]) goes to tmux, with `tmux load-buffer -w`: it lands in tmux's paste buffer (paste it in any tmux window with prefix `]`), and tmux passes it on to the clipboard of the terminal you are attached from, even over SSH. For that last step:

* tmux 3.2 or later, with `set-clipboard` set to `external` (tmux's default) or `on`. When it is `off`, wpmu says so once, at the first copy.
* A terminal that accepts the clipboard escape: iTerm2 with "Applications in terminal may access clipboard" turned on (Settings, General, Selection), kitty, WezTerm, Ghostty, Alacritty, foot, Windows Terminal, recent xterm. Terminal.app has no clipboard escape (OSC 52) at all, so with Terminal.app leave tmux's mouse off and select with a plain drag and Cmd+C (or, while wpmu has the mouse, Fn-drag and Cmd+C).

With an older tmux wpmu sends the escape itself; tmux passes it on with `set -g set-clipboard on` or with `set -g allow-passthrough on`.

A `~/.tmux.conf` for the wheel and copying in wpmu:

```
set -g mouse on
set -g set-clipboard on
```

Leave `mouse` off if you prefer selecting with a plain drag and Cmd+C in every window; the wheel then does in wpmu what it does in your other tmux windows (in Terminal.app it sends Up and Down, which recall your input history), and Page Up and Page Down scroll wpmu's history.

## Settings

* `/set mouse=auto|on|off`: see the table above ([[wpmu variables]]).
* `/set clipboard_osc52=off`: never send the clipboard escape.
* `%wpmu_clipboard` says how the last copy went: a program name (`pbcopy`), `tmux`, `osc52`, `osc52 via tmux`, or several joined with `+`.

## See also

[[/copy]], [[Getting around]], [[wpmu variables]]
