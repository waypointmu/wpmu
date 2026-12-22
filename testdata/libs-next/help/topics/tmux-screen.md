---
title: Running in tmux or screen
topics: screen, gnu screen, tmux-screen, tmux or screen, multiplexer, long-running, keep running, color_depth, WPMU_COLOR, NO_COLOR, term_probe
section: Using the client
order: 96
only: tui
---
# Running in tmux or screen

A common way to keep a game connection alive for weeks is to leave the client running in tmux or GNU screen. wpmu works in both. With the relay on (`/relay on`) you can leave it there and still connect the WaypointMU Client, or another wpmu, to it whenever you want a bigger screen, then disconnect again: [[Remote relay]]. Without a multiplexer, `/detach` and `wpmu -r` do the same job on one machine: [[/detach and wpmu -r]].

wpmu learns where it runs from the environment (`TMUX`, `STY`, or a `TERM` that starts with `tmux` or `screen`) and by asking the terminal. It asks again when the terminal changes under it, for example when you re-attach from another computer, so colours and the mouse follow the terminal you use now. `/set term_probe=off` stops the questions and uses the environment alone.

## tmux (recommended)

tmux answers wpmu's questions, and its answers describe what really reaches your screen, so detection works best there.

* **True colour** needs the outer terminal declared RGB in tmux, or tmux reduces the colours.
* **The mouse** needs tmux's `mouse on` for wpmu to take it. With tmux's mouse off, a plain drag selects with your terminal and wpmu leaves the mouse alone over plain output: [[Mouse, copying and tmux]].
* **Focus events** (`focus-events on`) let wpmu notice a re-attach at once. Without them it notices when the window is resized.
* **Copying**: a copy wpmu makes goes to tmux with `tmux load-buffer -w`, which fills tmux's paste buffer and your terminal's clipboard. It needs tmux 3.2 or newer and `set-clipboard` on or external (tmux's default); wpmu tells you once if it is off. `allow-passthrough on` lets the escapes wpmu sends reach the terminal through tmux.
* **Links**: wpmu keeps clickable links off inside tmux unless you set `/set links=on`; the terminal must also pass them on (tmux's `hyperlinks` feature).

A `~/.tmux.conf` that gives wpmu what it can use (for an outer terminal of `xterm-256color`):

```
set -g default-terminal "tmux-256color"
set -as terminal-features ",xterm-256color:RGB"
set -g mouse on
set -g focus-events on
set -g set-clipboard on
set -g allow-passthrough on
```

## GNU screen

screen is older, and what it can do depends on the version. It answers few of wpmu's questions, so wpmu is careful:

* **Colour**: no more than 256 colours, unless the terminal proves true colour when wpmu asks, or you set it yourself with `/set color_depth=24` or `WPMU_COLOR=24`. `COLORTERM` and the terminal's RGB entry are not trusted under screen, because screen 4 reads the numbers of a 24-bit colour as separate attributes.
* **macOS**: the screen that ships with macOS (4.00.03) turns 256 colours into 16, so wpmu picks 16 itself there. It recognises that version from screen's answer, so it needs `term_probe` on; otherwise set `WPMU_COLOR=16`.
* **Pictures**: only block-character graphics, never terminal image protocols.
* **The mouse** is off by default; `/set mouse=on` forces it.
* **No focus events**: a re-attach from another terminal is noticed when the window is resized.
* **Links**: off.

Newer screen builds do better than the one macOS ships, but if you have the choice, use tmux.

## Environment and settings

| | |
|---|---|
| `COLORTERM=truecolor` | says the terminal does 24-bit colour (ignored under screen) |
| `WPMU_COLOR` | `mono`, `16`, `256`, `24` or `auto`: the same values as `/set color_depth`; wins over detection, and over `NO_COLOR` |
| `NO_COLOR` | any value: no colour |
| `TERM` | `tmux-256color` in tmux, `screen-256color` in screen, or your terminal's own; names with `256` or ending in `-direct` are recognised |
| `LC_ALL`, `LC_CTYPE`, `LANG` | the first one that is set decides: a UTF-8 locale (such as `en_US.UTF-8`) turns on UTF-8 drawing |
| `/set color_depth`, `/set mouse`, `/set links`, `/set term_probe` | the same choices from inside wpmu; a `/set` always wins over detection ([[wpmu variables]]) |

See also [[Colours and readable text]].
