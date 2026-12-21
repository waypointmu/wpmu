# Running wpmu in tmux or GNU screen

[← wpmu README](../README.md)

A common way to keep a game connection alive for weeks is to leave the client running in tmux or screen. wpmu works
in both, and with the single-user remote relay (`/relay on`) you can leave it there and still connect the WaypointMU
desktop client (or another wpmu) to it when you want a bigger screen. This page says what to expect from each.

wpmu finds out where it runs from the environment (`TMUX`, `STY`, a `TERM` that starts with `tmux` or `screen`) and
from asking the terminal. It asks again when the terminal changes under it, for example when you re-attach from a
different computer, so colours and the mouse follow the terminal you are using now. `/set term_probe=off`
turns the questions off and uses the environment alone.

## tmux (recommended)

Inside tmux, tmux answers wpmu's questions, and its answers describe what actually reaches your screen. What to set up:

- **True colour** needs the outer terminal declared RGB in tmux, or tmux quietly reduces the colours.
- **The mouse** needs `mouse on`. wpmu also asks tmux whether its mouse is on: with tmux's mouse off, a plain drag selects
  with your terminal, and wpmu leaves the mouse alone over plain output.
- **Focus events** need `focus-events on`. Without them a re-attach is only noticed when the window is resized.
- **Passthrough.** `allow-passthrough on` lets wpmu's own escape sequences (its questions to the terminal and its
  clipboard copies) through tmux. wpmu draws no pictures inside tmux: it never uses sixel or iTerm images there, and
  uses Kitty graphics only if a probe finds them.
- **Hyperlinks.** Links are off by default inside tmux and screen. Turn on tmux's `hyperlinks` terminal feature and
  then `/set links=on` in wpmu.
- **Copying.** A copy made in wpmu (its own selection, `/copy`) goes to tmux with `tmux load-buffer -w -`, which fills tmux's
  paste buffer and the clipboard of the terminal tmux is attached to. Setting the clipboard through tmux needs tmux 3.2 or
  newer and `set-clipboard` on or external (tmux's default). If it is off, wpmu tells you once.

A `~/.tmux.conf` that gives wpmu everything (outer terminal `xterm-256color`):

```
set -g default-terminal "tmux-256color"
set -as terminal-features ",xterm-256color:RGB,xterm-256color:hyperlinks"
set -g mouse on
set -g focus-events on
set -g allow-passthrough on
```

## GNU screen

screen is the older tool, and what it can do depends on the version. It answers few of wpmu's questions, so wpmu is
cautious:

- Colours: no more than 256 unless a probe proves true colour or you set it yourself (`/set color_depth=24` or
  `WPMU_COLOR=24`). `COLORTERM` is not trusted under screen, because screen 4 reads the numbers of a 24-bit colour as
  separate attributes.
- The macOS build (4.00.03, from 2006) turns 256 colours into 16, so wpmu chooses 16 itself there. It recognises that
  build from screen's answer to its probe, so with `/set term_probe=off` set `WPMU_COLOR=16` yourself.
- Pictures are drawn with half blocks.
- Links are off by default (`/set links=on` turns them on).
- The mouse is off by default (`/set mouse=on` forces it).
- No focus events, so a re-attach from another terminal is only noticed when the window is resized.

Newer screen builds do better than the one macOS ships. If you have the choice, use tmux.

## Environment variables and settings that help

| | |
|---|---|
| `COLORTERM=truecolor` | tells wpmu the terminal does 24-bit colour (ignored under GNU screen) |
| `WPMU_COLOR` | the same values as `/set color_depth`: `mono`, `16`, `256`, `24` (or `auto`); wins over detection |
| `NO_COLOR` | any value: no colour (`/set color_depth` and `WPMU_COLOR` win over it, in that order) |
| `TERM` | `tmux-256color` in tmux, `screen-256color` in screen, or your terminal's own; `-256color` and `-direct` entries are recognised |
| `LC_ALL`, `LC_CTYPE`, `LANG` | a UTF-8 locale (for example `en_US.UTF-8`) turns on UTF-8 drawing; the first of these that is set is the one used |
| `/set color_depth`, `/set mouse`, `/set links`, `/set term_probe` | the same choices from inside wpmu; a `/set` always wins over detection |

See `/help mouse-tmux` for the mouse and copying under tmux, and [DETACH.md](DETACH.md) for `/detach` without a multiplexer.
