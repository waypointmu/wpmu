# Running wpmu in tmux or GNU screen

[← wpmu README](../README.md)

You can get the most out of your remote sessions with **tmux** or **screen**. Run wpmu inside it and your game
stays connected after you close the window or lose your network. Come back later and pick up where you left off,
with your colours, links and mouse intact.

**You may not need either one.** On macOS, Linux and FreeBSD, wpmu can do this itself: type `/detach` to get your
shell back, and `wpmu -r` to return. Closing the window or losing SSH detaches too, so your connections stay up.
Nothing sits between wpmu and your terminal, so there is no multiplexer to set up. See
[Detach and come back](DETACH.md). Use tmux if you also want splits, several programs or a session others can join.

Between tmux and screen, most people would be best served by tmux, as it takes full advantage of a modern
terminal. We recommend giving it a try. If you are coming over from screen, we even have a set of settings to
[make tmux feel like screen](#make-tmux-feel-like-screen).

That said, screen works too. It has been slower to learn what modern terminals can do, however, and its versions
from 4 to 5 each have their own quirks. Depending on yours, colours may be flattened, links may disappear or the
mouse may misbehave. See [what each screen version can do](#screen-versions) and the
[ready-made `.screenrc` for yours](#ready-made-screenrc).

## Contents

- [How they work, and how they differ](#how-they-work-and-how-they-differ)
- [Quick answers](#quick-answers)
- [Check what you have](#check-what-you-have)
- [Words used here](#words-used-here)
- [tmux](#tmux): [true colour](#true-colour-first), [versions](#tmux-versions), [ready-made configs](#ready-made-tmuxconf), [screen-style keys](#make-tmux-feel-like-screen), [mouse, copy, links, focus](#mouse-copying-links-and-focus)
- [GNU screen](#gnu-screen): [versions](#screen-versions), [history](#screen-history-what-arrived-when), [ready-made configs](#ready-made-screenrc), [true colour](#true-colour-in-screen-5), [mouse and copying](#mouse-and-copying-in-screen)
- [Your terminal](#your-terminal): [what each can do](#what-terminals-can-do), [PuTTY](#putty), [MobaXterm](#mobaxterm), [macOS](#macos-terminals), [Linux desktop terminals](#gnome-kde-konsole-and-other-linux-terminals)
- [SSH and nested sessions](#ssh-and-nested-sessions)
- [Problems and fixes](#problems-and-fixes)
- [Upgrading](#upgrading)
- [wpmu settings that help](#wpmu-settings-that-help)

## How they work, and how they differ

Both sit between your program and your terminal. The program (wpmu) draws to a **pretend terminal**
that tmux or screen keeps in memory. tmux or screen then redraws that picture on your real terminal.
That is why your session survives when you disconnect, and also why **they set the limit**: whatever the
middle layer does not understand (24-bit colour, links, the clipboard) never reaches your screen,
however good your terminal is.

```
wpmu  ->  tmux or screen (keeps its own copy of the screen)  ->  your terminal
```

**What attaching does.** The session runs in a background server. When you attach, the `screen` or `tmux`
command you typed finds that server through a local socket and hands it your terminal; the server then draws on it.

- **screen 4.0.x and older:** hands over the *name* of your terminal device (such as `/dev/pts/0`), and the server
  opens it itself. That is why `screen -r` after `su` to another user fails with `Cannot open your terminal`.
  Running `script /dev/null` first works around it.
- **screen 4.2 and newer, and tmux:** can pass the already-open terminal through the socket.
- **Where the socket is:** screen has one per session (`screen -ls` shows the folder). tmux has one per server,
  usually `/tmp/tmux-<your user number>/default`.

| | GNU screen | tmux |
|---|---|---|
| Age | 1987 | 2007 |
| Processes | each session has its own server process | one server holds all your sessions; each window you look through is a client of it |
| Learning about your terminal | mostly from the old terminal database (termcap/terminfo) and settings you write | terminfo, plus features it detects or you declare (`terminal-features`) |
| Splitting the window | regions, lost when you detach (unless you save the layout) | panes, kept with the session |
| New terminal abilities | arrive slowly | added in most releases |

## Quick answers

| You run | Do this |
|---|---|
| tmux 3.6 or newer | Add `RGB` for your terminal in `~/.tmux.conf`. wpmu then uses true colour by itself. |
| tmux 2.2 to 3.5 | Add `RGB` (or `Tc`), **and** tell wpmu: `set-environment -g COLORTERM truecolor`. |
| screen 5 | `truecolor on` in `~/.screenrc`, **and** `/set color_depth=24` in wpmu. |
| screen 4 | 256 colours is the limit. Never force 24-bit. |
| macOS's own screen (4.00.03) | 16 colours. Install tmux or a newer screen. |

## Check what you have

Run these **outside** tmux and screen, in a normal shell:

```sh
echo $TERM          # your terminal's name, for example xterm-256color
echo $COLORTERM     # "truecolor" means the terminal says it does 24-bit colour
tmux -V             # tmux version
screen -v           # screen version
locale              # should show UTF-8
```

Test for true colour. A smooth fade from red to green is good. Visible steps, wrong colours or blinking text are not.

```sh
awk 'BEGIN{for(i=0;i<78;i++)printf "\033[48;2;%d;%d;0m ",255-i*3,i*3; print "\033[0m"}'
```

Run the test again **inside** tmux or screen. If it is smooth outside and not inside, the fix is in the tmux or
screen setup.

To see what wpmu itself found, type `/bugreport` in wpmu. It prints a few `terminal:` lines with the colour count,
where it came from, mouse and links. Nothing is sent anywhere.

## Words used here

- **Outer terminal:** the program you type into (PuTTY, iTerm2, Konsole and so on). tmux and screen sit inside it.
- **`$TERM`:** only a *name* for a terminal type. `xterm-256color` is the name most terminals use. It does **not**
  limit you to 256 colours.
- **True colour (24-bit):** 16 million colours.
- **`RGB`:** the word that tells tmux "this outer terminal can show true colour".

## tmux

### True colour first

tmux does true colour. You only have to tell it that your outer terminal can.

1. Outside tmux, run `echo $TERM`. Say it prints `xterm-256color`.
2. Put that name in `~/.tmux.conf`:

```
set -as terminal-features ",xterm-256color:RGB"  # 24-bit colour; use your $TERM
```

`xterm-256color` here is **not** tmux being limited to 256 colours. It is just the name of your outer terminal.
The `:RGB` part after it switches on 24-bit colour. If `echo $TERM` prints another name, use that one.

To cover every terminal at once:

```
set -as terminal-features ",*:RGB"  # 24-bit colour, any terminal
```

Careful: this promises true colour even when you attach from a terminal that cannot show it (macOS Terminal before
macOS 26, PuTTY before 0.71). Colours then come out wrong.

**tmux older than 3.2** has no `terminal-features`. Use this instead (2.2 or newer):

```
set -ga terminal-overrides ",xterm-256color:Tc"  # 24-bit colour, older tmux
```

**tmux older than 3.6 needs one more line.** wpmu cannot ask these versions about true colour, so it stays at
256 colours unless something tells it:

```
set-environment -g COLORTERM truecolor  # wpmu uses 24-bit colour
```

This is safe: tmux still reduces the colours for any attached terminal that has no `RGB`. From 3.6, tmux sets
`COLORTERM=truecolor` itself.

**Then restart and verify.** The simplest way is to end all tmux sessions (`tmux kill-server`) and start again.
Inside tmux:

```sh
echo $COLORTERM                             # truecolor
tmux display -p '#{client_termfeatures}'    # 3.2 and newer: the list should include RGB
tmux info | grep -E ' (RGB|Tc):'            # should say true, not [missing]
```

Then run the [colour test](#check-what-you-have).

### tmux versions

What changes for you, by version:

| tmux | True colour | Links | Clipboard through tmux | Passthrough | wpmu notices a re-attach by focus | `.tmux.conf` |
|---|---|---|---|---|---|---|
| older than 2.2 | no | no | not checked | always allowed | no | none here |
| 2.2 to 3.1 | `Tc` + `COLORTERM` line | no | wpmu sends it itself; needs `set-clipboard on` | always allowed | no | [2.2 to 3.1](#tmuxconf-for-tmux-22-to-31) |
| 3.2 | `RGB` + `COLORTERM` line | no | yes | always allowed | no | [3.2](#tmuxconf-for-tmux-32) |
| 3.3 | `RGB` + `COLORTERM` line | no | yes | `allow-passthrough on` needed | no | [3.3](#tmuxconf-for-tmux-33) |
| 3.4 and 3.5 | `RGB` + `COLORTERM` line | yes | yes | `allow-passthrough on` needed | no | [3.4 and 3.5](#tmuxconf-for-tmux-34-and-35) |
| 3.6 and newer | `RGB` | yes | yes | `allow-passthrough on` needed | yes, with `focus-events on` | [3.6+](#tmuxconf-for-tmux-36-and-newer) |

From tmux 3.8 the mouse is on by default. The single `mouse` option exists since 2.1.

What common systems ship (checked December 2026; updates can change this):

| System | tmux | screen |
|---|---|---|
| macOS with Homebrew | 3.8a | 5.0.4 |
| macOS built in | none | 4.00.03 |
| Ubuntu 20.04 | 3.0a | 4.8.0 |
| Ubuntu 22.04 | 3.2a | 4.9.0 |
| Ubuntu 24.04 | 3.4 | 4.9.1 |
| Ubuntu 26.04 | 3.6a | 4.9.1 |
| Debian 11 | 3.1c | 4.8.0 |
| Debian 12 | 3.3a | 4.9.0 |
| Debian 13 | 3.5a | 4.9.1 |

For any other system, ask it: `tmux -V`, `screen -v`.

### Ready-made `.tmux.conf`

Change `xterm-256color` to what `echo $TERM` shows outside tmux.

#### .tmux.conf for tmux 3.6 and newer

```
set -g default-terminal "tmux-256color"  # what programs see
set -as terminal-features ",xterm-256color:RGB:hyperlinks"  # colour and links; use your $TERM
set -g mouse on                          # scroll, select, click
set -g focus-events on                   # window focus reports
set -g set-clipboard on                  # copy to your computer
set -g allow-passthrough on              # wpmu can ask your terminal
```

#### .tmux.conf for tmux 3.4 and 3.5

```
set -g default-terminal "tmux-256color"  # what programs see
set -as terminal-features ",xterm-256color:RGB:hyperlinks"  # colour and links; use your $TERM
set-environment -g COLORTERM truecolor   # wpmu uses 24-bit colour
set -g mouse on                          # scroll, select, click
set -g set-clipboard on                  # copy to your computer
set -g allow-passthrough on              # wpmu can ask your terminal
```

#### .tmux.conf for tmux 3.3

```
set -g default-terminal "tmux-256color"          # what programs see
set -as terminal-features ",xterm-256color:RGB"  # 24-bit colour; use your $TERM
set-environment -g COLORTERM truecolor           # wpmu uses 24-bit colour
set -g mouse on                                  # scroll, select, click
set -g set-clipboard on                          # copy to your computer
set -g allow-passthrough on                      # wpmu can ask your terminal
```

#### .tmux.conf for tmux 3.2

```
set -g default-terminal "tmux-256color"          # what programs see
set -as terminal-features ",xterm-256color:RGB"  # 24-bit colour; use your $TERM
set-environment -g COLORTERM truecolor           # wpmu uses 24-bit colour
set -g mouse on                                  # scroll, select, click
set -g set-clipboard on                          # copy to your computer
```

#### .tmux.conf for tmux 2.2 to 3.1

```
set -g default-terminal "screen-256color"        # what programs see
set -ga terminal-overrides ",xterm-256color:Tc"  # 24-bit colour, older tmux
set-environment -g COLORTERM truecolor           # wpmu uses 24-bit colour
set -g mouse on                                  # scroll, select, click
set -g set-clipboard on                          # copy to your computer
```

If programs complain about an unknown terminal `tmux-256color` (test with `infocmp tmux-256color`), use
`screen-256color` instead. Inside tmux wpmu still knows it is tmux.

If your outer terminal cannot do true colour, leave out the `RGB`/`Tc` and `COLORTERM` lines.

### Make tmux feel like screen

If your fingers know screen (including keeping Ctrl held: `Ctrl-A Ctrl-N`, `Ctrl-A Ctrl-D`), add this to `~/.tmux.conf` below the config above (or to `/etc/tmux.conf` for
everyone on the machine).

```
set -g prefix C-a                  # Ctrl-A, like screen
set -g prefix2 None
unbind-key C-b
bind-key a send-prefix             # Ctrl-A a types Ctrl-A
bind-key C-a last-window           # last window
# Each pair below works with Ctrl let go or held down, as in screen
bind-key c new-window              # new window
bind-key C-c new-window
bind-key n next-window             # next window
bind-key C-n next-window
bind-key Space next-window
bind-key C-Space next-window
bind-key p previous-window         # previous window
bind-key C-p previous-window
bind-key BSpace previous-window
bind-key C-h previous-window
bind-key w choose-window           # window list
bind-key C-w choose-window
bind-key k confirm-before -p "kill window #W? (y/n)" kill-window
bind-key C-k confirm-before -p "kill window #W? (y/n)" kill-window
bind-key d detach-client           # detach
bind-key C-d detach-client
bind-key D detach-client -P        # detach and log out
bind-key l refresh-client          # redraw
bind-key C-l refresh-client
bind-key x lock-session            # lock (needs the lock program)
bind-key C-x lock-session
bind-key z suspend-client          # suspend
bind-key C-z suspend-client
bind-key t clock-mode              # clock
bind-key C-t clock-mode
bind-key m show-messages           # past messages
bind-key C-m show-messages
bind-key [ copy-mode               # copy and scroll
bind-key Escape copy-mode          # also Ctrl-A Ctrl-[
bind-key ] paste-buffer            # paste
bind-key C-] paste-buffer
# the rest
bind-key '"' choose-window         # window list
bind-key "'" command-prompt -p "window:" "select-window -t '%%'"
bind-key A command-prompt -I "#W" "rename-window '%%'"
bind-key C-\\ confirm-before -p "quit and close everything? (y/n)" kill-session
bind-key ? list-keys               # list keys
bind-key S split-window -v         # split top/bottom
bind-key | split-window -h         # split left/right
bind-key Tab select-pane -t :.+    # move between panes
bind-key Q resize-pane -Z          # show only this pane
bind-key X break-pane -d           # take this pane out of the split
bind-key -r S-Up resize-pane -U 4  # resize: Shift+arrows
bind-key -r S-Down resize-pane -D 4
bind-key -r S-Left resize-pane -L 8
bind-key -r S-Right resize-pane -R 8
set -g base-index 1                # count from 1 (screen starts at 0)
setw -g pane-base-index 1
set -g renumber-windows on
set -g history-limit 50000         # scrollback lines
```

Then run `tmux source-file ~/.tmux.conf`, or start tmux again. One difference remains: tmux keeps your split
panes when you detach.

**Prefer your terminal's own mouse selection and copy?** Use `set -g mouse off` and `set -s set-clipboard off`
in place of the `on` lines above. You then drag to select and copy as usual, but the wheel no longer scrolls wpmu.
This suits macOS Terminal.

### Mouse, copying, links and focus

- **Mouse.** With tmux `mouse on`, the wheel scrolls wpmu's history and a drag copies. With it off, a plain drag
  selects with your terminal, and wpmu takes the mouse only while panels or popups are open. To select with your
  terminal while the mouse is on, hold Shift (Option in iTerm2, Fn in macOS Terminal) and drag.
- **Copying.** A copy made in wpmu (drag, or `/copy`) goes into tmux's paste buffer (paste with `Ctrl-B ]`) and,
  if your terminal allows it, to your computer's clipboard. See [what terminals can do](#what-terminals-can-do).
- **`set-clipboard`.** tmux always keeps its own paste buffer. This setting decides whether your computer's
  clipboard is touched too:

  | Value | Copying with tmux's own copy mode | A program inside tmux sending the clipboard code itself |
  |---|---|---|
  | `on` | goes to your computer's clipboard | allowed |
  | `external` (the default since tmux 2.6) | goes to your computer's clipboard | its direct request is ignored |
  | `off` | stays in tmux | ignored |

  wpmu on tmux 3.2 or newer copies through tmux itself, so `on` and `external` both work for it. On older tmux
  it needs `on`. Your terminal has to accept clipboard requests either way.
- **Links.** Three things are needed: tmux 3.4 or newer with `hyperlinks`, a terminal that shows links, and
  `/set links=on` in wpmu.
- **Focus.** `focus-events on` lets wpmu notice at once that you re-attached (tmux 3.6 and newer). On older tmux,
  resize the window a little and wpmu checks your terminal again.
- **Pictures.** wpmu uses block characters inside tmux, or Kitty graphics if it finds them
  (needs `allow-passthrough on`). It does not use sixel or iTerm images there.
- **tmux's key.** `Ctrl-B` belongs to tmux. Press it twice to send `Ctrl-B` to wpmu.

## GNU screen

What screen can do depends a lot on its version. wpmu is careful under screen: no mouse, no links, and no more
than 256 colours unless you say so.

### screen versions

**Reading `screen -v`:** screen pads each number to two digits. Find yours here before using the tables:

| `screen -v` says | It is | Use |
|---|---|---|
| `4.00.03` | 4.0.3 | [macOS](#screenrc-for-macos-built-in-screen-40003) on a Mac, [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) elsewhere |
| `4.01.00` to `4.06.02` | 4.1 to 4.6.2 | [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) |
| `4.07.00` to `4.09.01` | 4.7 to 4.9.1 | [Linux 4.7 to 4.9](#screenrc-for-linux-screen-47-to-49) |
| `5.00.00` and up | 5.0 and up | [5.0 and newer](#screenrc-for-screen-50-and-newer) |

So `Screen version 4.09.01 (GNU) 20-Aug-23` is **4.9.1**, not 4.0.9.

| | 4.00.03 (macOS built in) | 4.2 to 4.6 | 4.7 to 4.9 | 5.0.0 to 5.0.3 | 5.0.4 |
|---|---|---|---|---|---|
| Colours | 16 (256 is squashed) | 256 ¹ | 256 ¹ | 256, or true colour with `truecolor on` | same as 5.0.3 |
| 24-bit colour sent anyway | garbled (dim, black, blinking) | garbled | garbled | dropped while `truecolor` is off | same |
| wpmu mouse (`/set mouse=on`) | does not work | does not work | works | works | works |
| Focus reports | no | no | no | no | no |
| Clickable links | no | no | no | no | no |
| Clipboard | very short copies only ² | short copies only ² | short copies only ² | short copies only ² | short copies only ² |
| UTF-8, box, block, Braille | yes, with UTF-8 on | yes | yes | yes | yes |
| Newer block characters (sextants) | shown as `�` | yes | yes | yes | yes |
| Best `.screenrc` | [macOS](#screenrc-for-macos-built-in-screen-40003) | [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) | [Linux 4.7 to 4.9](#screenrc-for-linux-screen-47-to-49) | [5.0+](#screenrc-for-screen-50-and-newer) | [5.0+](#screenrc-for-screen-50-and-newer) |

¹ If screen was built with 256-colour support. Debian's package is.

² This is about copying to your computer *through* screen, which matters over SSH. About 180 characters on 4.00.03
and about 550 on newer versions; longer copies arrive broken and leave stray letters on screen. 5.0.4 also accepts
clipboard requests from programs directly, but wpmu uses the older method. On your own computer wpmu uses the
system clipboard and has no such limit.

GNU released no 4.1 version, but some systems shipped development snapshots called 4.1.0.

### screen history: what arrived when

| Feature | First in | Notes |
|---|---|---|
| Passing clipboard codes through to your terminal | 3.9.4 or earlier | short copies only |
| Split window, top and bottom | 3.9 | |
| **Mouse passed to programs** (xterm style) | **3.9.8** (3.9.4 has none) | old-style reports only; wpmu cannot read them |
| UTF-8 | 3.9.9 | wide characters from 3.9.11 |
| **256 colours** | **3.9.11** (2002), "experimental" | only if built with `--enable-colors256`; always built in from 5.0.0 |
| Side by side (vertical) split, layouts | 4.2.0 (2014) | also in 4.1.0 snapshots and some patched 4.0.3 packages |
| Mouse for screen itself (`mousetrack`: pick a region, copy mode) | 4.2.0 | also in 4.1.0 snapshots |
| **Newer (SGR) mouse reports, needed for wpmu's mouse** | **4.7.0** (2019) | |
| **True colour** (`truecolor on`) | **5.0.0** (2024) | |
| Bracketed paste (pasted text is marked as pasted) | 5.0.0 | |
| Clipboard requests from programs (OSC 52) | 5.0.4 (2026) | |
| Clickable links, focus reports | never (up to 5.0.4) | |

Release by release:

| Release | When | What matters here | `.screenrc` |
|---|---|---|---|
| 3.9 to 3.9.7 | from 1999 | split (top and bottom); 3.9.4 has no mouse, no UTF-8, no 256 colours | none here |
| 3.9.8 to 3.9.10 | to 2001 | mouse passed to programs (3.9.8), UTF-8 (3.9.9) | none here |
| 3.9.11 to 3.9.15 | 2002 to 2003 | 256 colours as a build option | [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) ¹ |
| 4.0.0 to 4.0.3 (also written 4.00.0x) | to 2006 | nothing new for colour, mouse or UTF-8 | [macOS](#screenrc-for-macos-built-in-screen-40003) or [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) |
| 4.1.0 | never released | snapshots: vertical split, layouts, `mousetrack` | [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) |
| 4.2.0, 4.2.1 | 2014 | first release with those three | [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) |
| 4.3.x to 4.6.x | 2015 to 2017 | nothing new for the features above | [Linux 4.0.3 to 4.6](#screenrc-for-linux-screen-403-to-46) |
| 4.7.0 | 2019 | SGR mouse | [Linux 4.7 to 4.9](#screenrc-for-linux-screen-47-to-49) |
| 4.8.0, 4.9.x | 2020 to 2023 | nothing new for the features above | [Linux 4.7 to 4.9](#screenrc-for-linux-screen-47-to-49) |
| 5.0.0 to 5.0.3 | 2024 to 2026 | true colour, bracketed paste, 256 colours always built in | [5.0+](#screenrc-for-screen-50-and-newer) |
| 5.0.4 | December 2026 | OSC 52 clipboard | [5.0+](#screenrc-for-screen-50-and-newer) |

¹ Only if built with 256 colours; otherwise use the [macOS one](#screenrc-for-macos-built-in-screen-40003). 3.9.11 does not know the `altscreen`
line, so delete it there.

Who shipped what:

| System | screen | 256 colours built in |
|---|---|---|
| macOS (built in) | 4.00.03 | **no** (16 colours) |
| Red Hat / CentOS 6 | 4.0.3 | yes |
| Red Hat / CentOS 7 | 4.1.0 snapshot | yes |
| EPEL 8 / 9 (add-on packages) | 4.6.2 / 4.8.0 | not checked |
| CentOS 5 | 4.0.3 | not checked |
| Debian 6 | 4.0.3 | not checked |
| Debian 7 | 4.1.0 snapshot | not checked |
| Debian 8, 9, 10 | 4.2.1, 4.5.0, 4.6.2 | not checked |
| Ubuntu 12.04 | 4.0.3, patched: vertical split and layouts | yes |
| Ubuntu 16.04, 18.04 | 4.3.1, 4.6.x | not checked |
| Debian 11 to 13, Ubuntu 20.04 and newer | 4.8.0 to 4.9.1 (table [above](#tmux-versions)) | yes on Debian 11 and 13; others not checked |
| Homebrew | 5.0.4 | yes |

Distributions can add their own patches, so a package may do more or less than its number says.

**Old Linux systems with 4.0.3:** wpmu takes any 4.00.03 to be macOS's and picks 16 colours. If yours was built
with 256 colours, say `/set color_depth=256`.

This history comes from screen's NEWS and ChangeLog files, release source archives, its git history, and the
distributions' package files. Releases 3.9.5 to 3.9.7 and 4.0.0 to 4.0.1 were not checked.

### Ready-made `.screenrc`

Put one of these in `~/.screenrc`. Check your version with `screen -v`. New settings apply to new sessions.
`screen -U` also forces UTF-8.

#### .screenrc for macOS built-in screen 4.00.03

16 colours only, so it does not claim 256.

```
startup_message off  # no welcome page
term screen          # 16 colours
defutf8 on           # box and block characters
defbce on            # keep background on clear
altscreen on         # restore screen after full-screen apps
defscrollback 10000  # scrollback lines
```

#### .screenrc for Linux screen 4.0.3 to 4.6

**Not for macOS.** macOS calls its own screen 4.00.03, the same number as 4.0.3, but that build has no 256
colours: use [the macOS one](#screenrc-for-macos-built-in-screen-40003). This is for Linux and other builds with 256 colours.

**Mouse: not in wpmu.** These versions only pass on the old kind of mouse report, which wpmu does not read.
Leave `/set mouse` alone; `/set mouse=on` may type junk. No `.screenrc` line changes this. Use the keyboard,
or move to tmux.

```
startup_message off   # no welcome page
term screen-256color  # 256 colours
defutf8 on            # box and block characters
defbce on             # keep background on clear
altscreen on          # restore screen after full-screen apps
defscrollback 10000   # scrollback lines
```

#### .screenrc for Linux screen 4.7 to 4.9

**Mouse: works.** screen 4.7 added the modern mouse reports and passes them on by itself. Type `/set mouse=on`
in wpmu. The lines are the same as for older versions.

```
startup_message off   # no welcome page
term screen-256color  # 256 colours
defutf8 on            # box and block characters
defbce on             # keep background on clear
altscreen on          # restore screen after full-screen apps
defscrollback 10000   # scrollback lines
```

#### .screenrc for screen 5.0 and newer

```
startup_message off   # no welcome page
term screen-256color  # 256 colours
defutf8 on            # box and block characters
defbce on             # keep background on clear
altscreen on          # restore screen after full-screen apps
defscrollback 10000   # scrollback lines
truecolor on          # screen 5 can do true 24-bit colour
```

### True colour in screen 5

Both steps are needed:

1. `truecolor on` in `~/.screenrc` (or, in a running session, `Ctrl-A :truecolor on`).
2. `/set color_depth=24` in wpmu, or `export WPMU_COLOR=24` before you start wpmu.

wpmu does **not** find this out by itself. screen does not answer the question, and `COLORTERM` is ignored under
screen because it only describes the outer terminal.

If you do step 2 without step 1, colours vanish. If you do step 2 on screen 4, colours are garbled. Undo it with
`/set color_depth=auto`.

### Mouse and copying in screen

- The mouse is off under screen. `/set mouse=on` turns it on; use it only with screen 4.7 or newer. On older
  versions the mouse does not work and can type junk (`/set mouse=off` to stop).
- To copy with screen itself: `Ctrl-A [`, move, press space, move, press space. Paste with `Ctrl-A ]`.
- **screen's key.** `Ctrl-A` belongs to screen. To send `Ctrl-A` (start of line) to wpmu, press `Ctrl-A` then `a`.
- A few odd letters such as `$qm+q524742` may flash on screen when wpmu starts or is resized. These are wpmu's
  questions to the terminal, which screen passes through. `/set term_probe=off` stops them. On macOS's screen, also
  set `WPMU_COLOR=16` then.

## Your terminal

**Your terminal is usually not the problem.** Most current terminals show true colour. When colours look wrong,
look first at tmux or screen **on the server**, and at `COLORTERM`, which SSH normally does not pass along.
tmux and screen can only pass on what your outer terminal can show.

### What terminals can do

All of these show 256 colours and UTF-8 box, block and Braille characters (a missing character is a font problem).
"Copy from programs" means a program on the server can put text on your computer's clipboard. "Links" means
clickable links sent by a program. "?" means we did not check.

| Terminal | True colour | Copy from programs | Links |
|---|---|---|---|
| macOS Terminal, macOS 26 and newer | yes | ? (older versions: no) | ? |
| macOS Terminal, before macOS 26 | no | no | ? |
| iTerm2 | yes | yes, after you allow it | yes |
| Ghostty | yes | yes | yes |
| Kitty | yes | yes | yes (0.19+) |
| WezTerm | yes | yes | yes |
| Alacritty | yes | yes | yes (0.11+) |
| Windows Terminal | yes | yes | yes (1.4+) |
| Windows console (conhost) | yes (Windows 10 and newer) | ? | ? |
| PuTTY | yes (0.71+) | no | no |
| MobaXterm | yes (8.3+) | optional, 26.7+ | ? |
| GNOME Terminal and other VTE terminals | yes | no | yes (VTE 0.50+) |
| KDE Konsole | yes | yes (24.12+) | off until you allow them in the profile |
| xterm | yes in current builds | off by default | no |
| Termux (Android) | yes | yes | no |

VTE is what GNOME Terminal, Xfce Terminal, Tilix and Terminator are built on.

The mouse works with wpmu in current terminals (checked in the source of PuTTY and Termux; not tested in each of
the others).

### PuTTY

PuTTY's defaults give wpmu only 16 colours, because it calls itself `xterm`. Change these, then **Save** the session:

| Where in PuTTY | Set | Why |
|---|---|---|
| Connection > Data > Terminal-type string | `xterm-256color` (or `putty-256color` if your server has it) | 256 colours |
| Window > Colours > Allow terminal to use xterm 256-colour mode | on (default) | 256 colours, PuTTY 0.58+ |
| Window > Colours > Allow terminal to use 24-bit colours | on (default) | true colour, PuTTY 0.71+ |
| Window > Translation > Remote character set | `UTF-8` | box and block characters |
| Window > Appearance > Font | another font, if you see empty boxes | missing characters |
| Window > Selection > Shift overrides application's use of mouse | on (default) | Shift-drag selects and copies |
| Terminal > Features > Disable xterm-style mouse reporting | off (default) | wpmu's mouse |
| Connection > Seconds between keepalives | `60` | stops idle connections being dropped |

Then, for true colour, tell wpmu (PuTTY cannot be asked):

- without tmux or screen: `export COLORTERM=truecolor` in `~/.profile` on the server;
- with tmux: use a [ready-made config](#ready-made-tmuxconf) with your terminal-type string in it;
- with screen 5: see [True colour in screen 5](#true-colour-in-screen-5).

**Mouse:** works without changing anything. Turn it on in wpmu with `/set mouse=on`; hold Shift while
dragging to select.

PuTTY sends no focus reports (resize the window after re-attaching) and takes no clipboard from programs, so copy
with Shift-drag. Use a recent PuTTY (0.85 at the time of writing).

### MobaXterm

MobaXterm has had true colour since version 8.3.

- On the server, run `echo $TERM`. If it says `xterm`, set the session's terminal type to `xterm-256color`.
- Tell wpmu about true colour: `export COLORTERM=truecolor` in `~/.profile` on the server, or
  `/set color_depth=24`. With tmux or screen, also do their setup above.
- To let wpmu copy to your Windows clipboard, use MobaXterm 26.7 or newer and turn on its OSC 52 option.
- **Mouse:** works without changing anything. In wpmu type `/set mouse=on`, and with tmux keep `set -g mouse on`.
  Hold Shift while dragging to select and copy the normal way. If the mouse misbehaves, right-click the session,
  choose *Change terminal settings*, and under Terminal > Features make sure *Disable xterm-style mouse reporting*
  is unticked.
- If lines or blocks look wrong, set the session to UTF-8 and try another font.

### macOS terminals

- **Terminal** shows true colour from macOS 26
  ([Apple's feature list](https://www.apple.com/os/pdf/All_New_Features_macOS_Tahoe_Sept_2025.pdf)). On older
  macOS use `/set color_depth=256` and do not add `RGB` in tmux.
- **iTerm2, Ghostty, Kitty, WezTerm and Alacritty** all do true colour. In iTerm2 turn on "Applications in
  terminal may access clipboard" for copying.
- The **`screen` built into macOS** is very old (4.00.03). That is screen's limit, not your terminal's.

### GNOME, KDE Konsole and other Linux terminals

GNOME Terminal, Konsole and other current Linux terminals show true colour. On the same computer they set
`COLORTERM=truecolor`, and wpmu just works.

**Over SSH, `COLORTERM` is normally not passed to the server.** Pick one:

- Add `export COLORTERM=truecolor` to `~/.profile` on the server (only if you never log in from a weaker terminal).
- Or pass it along: `SendEnv COLORTERM` in `~/.ssh/config` on your computer, and `AcceptEnv COLORTERM` in the
  server's `sshd_config` (needs administrator rights).
- Or, in wpmu, `/set color_depth=24`.

With tmux or screen on the server, you also need their setup above. Note that a running tmux or screen keeps the
environment it started with.

## SSH and nested sessions

- **Run tmux or screen on the server**, where wpmu runs. It then survives a dropped connection:
  `tmux attach -d` or `screen -d -r` brings it back.
- **SSH from inside tmux or screen to the server:** if your local `$TERM` starts with `screen`, wpmu on the server
  thinks it is running in GNU screen (no mouse, no true colour). With local tmux, set
  `default-terminal "tmux-256color"` there.
- **tmux inside screen, or screen inside tmux:** wpmu follows screen's limits. Check with `echo $STY`: if it prints
  anything, screen is involved, even when you think you are only in tmux. A tmux server started from inside screen
  keeps that until you restart it. Avoid nesting if you can.
- **Two layers of tmux** (local and server): both need `RGB`.
- **Attaching from different computers:** the colour settings must suit the weakest terminal you use.
- `/relay on` lets the WaypointMU desktop client or another wpmu connect to a wpmu that is running in tmux or
  screen. [`/detach`](DETACH.md) does a similar job without either.

## Problems and fixes

| You see | Where | What to do |
|---|---|---|
| Colours look flat or banded | tmux | Add `RGB`; before 3.6 add the `COLORTERM` line. See [True colour first](#true-colour-first). |
| Colours look flat | screen 4 | That is 256 colours, its limit. Use tmux for more. |
| Only 16 colours | macOS built-in screen | [Upgrade](#upgrading). |
| Only 16 colours | screen 4.0.3 on old Linux | `/set color_depth=256`. |
| Only 16 colours | PuTTY | Set the terminal-type string. See [PuTTY](#putty). |
| Dim, black or blinking text | screen 4 | `/set color_depth=auto`; unset `WPMU_COLOR`. |
| Some colours missing | screen 5 | Add `truecolor on`, or `/set color_depth=auto`. |
| Colours wrong after attaching elsewhere | tmux, screen | This terminal lacks true colour. Resize, or `/set color_depth=256`. |
| `q`, `x`, `_` or boxes instead of lines | any | Use a UTF-8 locale; `tmux -u` or `screen -U`; in PuTTY set UTF-8. |
| `�` in pictures | macOS built-in screen | Upgrade. |
| Wheel does not scroll | tmux | `set -g mouse on`. Page Up and Page Down always work. |
| Junk typed when clicking | screen older than 4.7 | `/set mouse=off`. |
| Cannot select text | any | Hold Shift (Option in iTerm2, Fn in macOS Terminal) while dragging. |
| Copy does not reach your computer | tmux | `set -g set-clipboard on`; check your terminal allows it. |
| Long copy arrives broken | screen over SSH | Copy less at a time, or use your terminal's selection. |
| No clickable links | tmux | 3.4+, `hyperlinks`, `/set links=on`. screen cannot do links. |
| Re-attach not noticed | screen, tmux before 3.6 | Resize the window a little. |

## Upgrading

```sh
brew install tmux          # macOS (and screen 5: brew install screen)
sudo apt install tmux      # Debian, Ubuntu (your release's version)
sudo dnf install tmux      # Fedora and relatives
```

- **End old sessions first.** A running tmux or screen stays on the old version.
- On macOS, `/usr/bin/screen` stays. Run `which screen`: it should show Homebrew's (for example
  `/opt/homebrew/bin/screen`). Open a new shell if it does not.
- A distribution keeps the same version for the whole release. For a newer one, upgrade the system, use its
  backports, or build from source.

## wpmu settings that help

| | |
|---|---|
| `/set color_depth=` | `mono`, `16`, `256`, `24` or `auto`. Wins over everything. |
| `WPMU_COLOR` | The same values, set in the shell. |
| `COLORTERM=truecolor` | Says the terminal does 24-bit colour. Ignored under screen. |
| `NO_COLOR` | Any value turns colour off (unless one of the two above is set). |
| `/set mouse=` | `auto`, `on` or `off`. |
| `/set links=` | `auto`, `on` or `off`. |
| `/set term_probe=off` | Stops wpmu asking the terminal questions. |
| `LANG`, `LC_ALL`, `LC_CTYPE` | A UTF-8 locale such as `en_US.UTF-8` turns on box drawing. |

In wpmu, `/help mouse-tmux` has more on the mouse and copying.
