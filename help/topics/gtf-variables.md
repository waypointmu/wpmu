---
title: wpmu variables
topics: gtf-variables, variables-gtf, wpmu-variables
section: Reference
order: 50
---
# wpmu variables

Variables are set with `/set name=value`, shown with `/set name`, and used as `%name` — [[Configuration and startup files]]. This page covers the variables that wpmu sets itself and the TinyFugue ones that shape wpmu's screen. The squatter and console protocol have settings of their own: [[Squatter settings]] and [[CMCP settings]]. The rest of the language's variables are in the TinyFugue manual (`/help tf variables`).

## Set by wpmu (read only for practical purposes)

| variable | holds |
|---|---|
| `version` | wpmu's version line, for example `WaypointMU version 0.0.2 (wpmu), compatible with TinyFugue 5.0 beta 8` |
| `TFVERSION` | the TinyFugue release wpmu is compatible with (`5.0 beta 8`); what `/ver` returns |
| `TFLIBDIR` | the folder of the standard library files (`tf/` in the library) |
| `GTFLIBDIR` | the folder of wpmu's own scripts and demos |
| `HOME` | your home folder |
| `TERM` | your terminal type, from the environment |

After a `/restart` these are refreshed to describe the new program.

## Screen and text

These are TinyFugue variables that wpmu reads and obeys. wpmu looks at them each time it draws, so a `/set` has an immediate effect.

| variable | default | meaning |
|---|---|---|
| `more` | off | pause output at the end of a screenful — [[Getting around]] |
| `isize` | 3 | height of the input window, in lines |
| `status_height` | 1 | number of rows of the status line |
| `visual` | on | the three-part screen; `off` is non-visual mode (`/visual`) |
| `wrap` | on | wrap long lines; `wrapsize` sets the width, `wrapspace` the indent of the continuation, `wrappunct` also affect where lines break |
| `login` | on | log in automatically when connecting (`-l` turns it off for one run) |
| `textdiv` | on | print a divider before text that arrived while a world was in the background; `off` or `clear` stops it |
| `textdiv_str` | `=====` | the divider |
| `alert_attr` | `Br` | how the status-line alert looks (bold, reverse) |
| `alert_time` | 5 | how many seconds it stays |
| `virtscreen` | on | one window per world. `off` (a shared window) is not implemented |

At startup wpmu sets `wrapsize` to the width of your terminal minus one and `visual` on. If you resize the window it follows.

## Terminal

wpmu finds out what your terminal can do: first from the environment (`TERM`, `COLORTERM`, `TERM_PROGRAM`, tmux and screen, `NO_COLOR`, `WPMU_COLOR`), then by asking the terminal itself with one batch of queries at startup. It asks again when the window is resized and when the terminal regains focus (for example after re-attaching tmux from another terminal), and it follows light/dark theme switches when the terminal reports them. The replies never reach the input line or the game. These variables override what it finds; they are unset (auto) until you `/set` them, usually in your rc file. A bad value is reported with a `%` line and the previous setting is kept.

| variable | values | meaning |
|---|---|---|
| `color_depth` | auto, mono, 16, 256, 24 | colours wpmu draws with. 24 is true colour; 256 and 16 pick the nearest colour by eye (OKLab). mono draws attributes only. auto detects it; `NO_COLOR` means mono |
| `mouse` | auto, on, off | wpmu takes the mouse: the wheel scrolls the history (and a panel under the pointer), a drag selects and copies, clicks work in panels and CMCP screens. auto is on in a terminal while wpmu draws its own screen (not with `/visual off`, under GNU screen or in reader mode). off leaves the wheel and selection to the terminal. While it is on, Shift-drag (Option-drag in iTerm, Fn-drag in Terminal.app) still uses the terminal's own selection |
| `images` | auto, kitty, sixel, halfblock, off | how pictures are drawn (for later use: wpmu draws none yet) |
| `links` | auto, on, off | clickable links (OSC 8) where the terminal supports them (for later use) |
| `term_probe` | on, off | ask the terminal what it supports. off uses the environment only |
| `theme` | auto, dark, light | whether the terminal background is dark or light. auto follows the terminal |

The depth decides what the game is told too: the terminal type wpmu sends reports true colour when the depth is 24.

Inside tmux, true colour needs `set -as terminal-features ',*:RGB'` in `~/.tmux.conf`. The mouse reaches wpmu only with `set -g mouse on`: then the wheel scrolls wpmu's history and clicks and drags reach its panels and selection (tmux passes them on because wpmu asks for mouse reports). With tmux's mouse off, tmux never sees the wheel and the outer terminal handles it: most send Up and Down for it on tmux's screen, which wpmu reads as keys (your input history), so use Page Up and Page Down there.

At startup on a terminal wpmu prints the WaypointMU beacon above its banner, in the colours the terminal has (plain ASCII without colour or UTF-8; nothing on a terminal narrower than 50 columns); it scrolls away like any other output. `/set startup_art=off` in your rc file turns it off; it is never shown with `-n` or `-q`, headless, or when the output is not a terminal.

`/restart` plays a short portal as the new binary takes over: a ring of energy opens, the old version is drawn into its rippling pool, a warp and a flash mark the hand-over, and the new version rises out of the pool (about 2 seconds; the connections wait in the meantime and nothing is lost or sent). How it is drawn depends on the terminal: 24-bit colour with UTF-8 gets the full portal (sextant characters on kitty, WezTerm, iTerm2, Ghostty and foot, quadrants elsewhere), 256 colours a simpler one, 16 colours or no UTF-8 an ASCII ring, and a terminal with no colour or smaller than 40 by 14 a one-line notice.

| variable | values | meaning |
|---|---|---|
| `restart_art` | full, simple, off | the /restart portal. Unset lets the terminal decide; `full` also uses sextants where they are not known to be safe; `simple` keeps it to the 256-colour portal; `off` skips it |
| `reduced_motion` | on, off | `on` replaces animations (the /restart portal) with a one-line notice |

## MXP and Pueblo

| Variable | Values | Default | Meaning |
|---|---|---|---|
| `mxp` | `auto`, `on`, `off` | `auto` | `auto` accepts MXP when the game offers it (telnet option 91); `on` also parses open tags without negotiation; `off` refuses MXP, as wpmu did before |
| `pueblo` | `auto`, `on`, `off` | `auto` | `auto` answers a Pueblo game's banner in its first 50 lines; `off` never does |
| `mxp_link_key` | `on`, `off` | `on` | `off` leaves Esc-; to TinyFugue's /complete binding even while links are shown |

While a game uses MXP or Pueblo its links are underlined. **Esc-;** (Alt-;) selects the newest link on screen and each further Esc-; the one before it (the selection is shown reversed); **Enter** activates it and **Esc** leaves. With the mouse on, a click on a link activates it. A send link goes to the game as one typed line, never as a TF command; a prompt link fills the input line; a web address is printed. Esc-; is TinyFugue's `/complete user_defined` key: wpmu takes it only while a link is on screen. TF triggers see the text with the markup removed; a game without MXP or Pueblo is shown exactly as before.

## Other places to look

* `/set` with no arguments lists every variable, and `/listvar` searches them.
* [[Commands and variables index]] points to the topic for each wpmu setting.
* Variables can be tested by scripts and used in panel templates as `{var:name}` — [[Panel templates]].

## Script limits

Limits that stop a runaway Lua or JavaScript package without stopping the game. They are unset (so the defaults apply) until you `/set` them, usually in your rc file. They apply to Lua now (JavaScript later); a bad value is reported with a `%` line and ignored. `/worldset` overrides them for one world. TF macros are never timed: they keep TinyFugue's own `max_iter` and `max_recur`.

| variable | default | meaning |
|---|---|---|
| `script_soft_deadline` | `100ms` | a handler call running longer is logged |
| `script_deadline` | `1000ms` | a handler call running longer is stopped |
| `script_alias_deadline` | `5s` | the limit for aliases on typed input and the console |
| `script_load_deadline` | `5s` | the limit for loading a script or package |
| `script_memory` | `64M` | memory for a world's packages: exact for JavaScript; for Lua, how much memory may grow during one call |
| `script_memory_ext` | `128M` | the same for client extensions |
| `lua_max_instructions` | `50000000` | Lua instructions per call |
| `script_send_rate` | `50` | commands a package may send per second |
| `script_breach_max` | `3` | stopped calls within `script_breach_window` that switch the package off |
| `script_breach_window` | `60s` | see `script_breach_max` |

Times take `ms`, `s` or `m`; a plain number is milliseconds. Sizes take `K`, `M` or `G`. A world can override any of them with `/worldset <world> script_memory=128M` (see [[Worlds]]).

