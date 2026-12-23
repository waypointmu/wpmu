# WaypointMU (wpmu)

WaypointMU (`wpmu`) is a fully compatible TinyFugue-style client for MUDs, MUSHes and other text games. Its
interface is like TinyFugue's and your scripts and libraries run as they are, so if you used TinyFugue you are at
home from the first line. And it brings you into the modern day: remote relays that keep you connected, real menus
and panels, mouse support, 256 and true colour, and the protocols today's games speak.
It is built to work hand in hand with the WaypointMU family of clients, which share its engine.

**Website: [www.waypointmu.net](https://www.waypointmu.net)**

The name is the idea: a *waypoint* is a stop on the way. wpmu can sit on a server that looks forward, as a
waypoint between you and the game, holding the connection and relaying you to it.

## What it is

### 1. Feels like TinyFugue, runs its scripts

- **Full scripting compatibility.** It reads and runs TinyFugue scripts and library files. The screen is laid
  out like TinyFugue's (output window, status line, input window), the default key bindings are the same
  (TinyFugue's own `kbbind.tf` runs unmodified), and TinyFugue's commands, macros, triggers, hooks and
  functions work as they do there. TinyFugue's standard library is used unmodified. The scripting engine is
  the separate [gtfparser](https://github.com/waypointmu/gtfparser) module.
- **One engine family.** wpmu uses the same engine modules as the WaypointMU Client
  ([waypointmu](https://github.com/waypointmu/waypointmu) for connections, packages and GMCP+, gtfparser for
  scripting), so what a game sends and what a package does is the same in wpmu and in the desktop client, and
  the two can work together through a relay (below).
- **Modern connections.** Telnet with GMCP, MSDP, MSSP, MCCP2, NAWS, TTYPE/MTTS, CHARSET, EOR/GA and TLS.
- **More ways to script.** Lua (`/lua`, `/loadlua`) and JavaScript (`/js`, `/loadjs`) beside TinyFugue's own
  language, and packages for games that speak GMCP+.

### 2. The best of both worlds: a shell client and a desktop client, one long-running connection

Plenty of players run TinyFugue inside a remote tmux or screen session, so their connection to the game stays up
for weeks while they are away. It works, but there is a catch: that connection lives in a terminal, so you can
never use a desktop client with it.

With wpmu you keep the long-running connection and get the desktop too. Work in your Unix shell as you always have.
When you want a bigger, more immersive screen with desktop tools around it, connect the WaypointMU desktop client
(or another wpmu) to your wpmu as a **remote relay**. Disconnect whenever you like: the relay keeps your game
connections alive, with your scrollback, so you pick up exactly where you left off, from the shell or from the desktop.

```
wpmu                       start wpmu as normal, in tmux or screen, or just in your terminal
/relay on                  start the relay; it prints the address it listens on
/relay pair                print a one-time pairing code and the TLS fingerprint
/attach host[:port] code   from another wpmu: show the relay's worlds here (also /attach suspend, /attach resume, /detach)
```

There is more than one way to keep it running:

- **In tmux or screen.** Start wpmu as normal, turn the relay on, make a pairing code, and leave it running in a
  tmux or screen session. It is your shell client the whole time, and the desktop client can connect to it whenever
  you like. wpmu recognises both, and notices when you re-attach from a different terminal, so its colours and mouse
  follow you. tmux is the better choice (see below).
- **No multiplexer at all.** `/detach` puts the whole client in the background and gives you the shell back; `wpmu -r`
  brings it back, on this terminal or another. Nothing is saved and loaded again: connections, scrollback, the input
  line, widgets, scripts and timers are simply still there ([`docs/DETACH.md`](docs/DETACH.md)).
- **No screen at all.** `wpmu --headless` runs with no terminal, as a service or from a script. Put `/set squatter=on`
  in your rc file and the relay starts with it.

Whichever you choose:

- **Come and go.** Displays attach and detach; the game connections stay. You can even have the shell and the desktop
  attached at once.
- **Safe by default.** The link uses TLS with a pinned certificate, device keys and one-time pairing codes, and each
  paired device has a role (viewer, operator or admin).
- **Always on.** Put `/set squatter=on` in your rc file (`~/.wpmurc`) to start the relay every time. (The relay used to
  be called the squatter; its settings are still named `squatter_*`.)

**tmux or screen?** tmux, if you have the choice. wpmu asks tmux what the terminal can really do, so true colour, the
mouse, focus reports (which catch a re-attach from another terminal) and copying to your clipboard all work once tmux
is set up for them. GNU screen is the older tool and its support depends on its version, so wpmu is cautious with it:
no more than 256 colours unless you set true colour yourself, the mouse off by default, links off, and no focus reports.
The macOS build of screen (4.00.03, from 2006) is the weakest and gets 16 colours. A few environment variables help
(`COLORTERM`, `WPMU_COLOR`, `NO_COLOR`, a UTF-8 locale), and tmux wants a few lines in `~/.tmux.conf`. The details are in
[`docs/TMUX-AND-SCREEN.md`](docs/TMUX-AND-SCREEN.md).

See `/help attach`, [`docs/SQUATTER.md`](docs/SQUATTER.md) and [`docs/SWP-GTF.md`](docs/SWP-GTF.md).

### 3. A real screen, not just a scrolling terminal

wpmu draws its own screen (it does not use a curses library) and stays inside what your terminal can do. Click a picture to see it full size.

#### Menus and forms

`/addworld` with no arguments opens a form for a new world (name, host, port, character and password, type, group,
TLS); `/listworlds -g` opens the world manager (list, connect, add, edit, delete, save). Both are real boxes over the
game, with keys and buttons. With any other arguments, and from scripts, both commands are TinyFugue's, unchanged. A
macro can open them with `/wpmu_dialog`.

[![The Add world form: name, host, port, character, password, type, game type, group, TLS and a Save to worlds.tf box, with Add and Cancel buttons](docs/images/addworld-thumb.webp)](docs/images/addworld.webp)

[![The world manager: a box over the game with the list of worlds and Connect, Add, Edit, Delete, Save and Close buttons](docs/images/worlds-thumb.webp)](docs/images/worlds.webp)

#### Panels and widgets

Sidebars, top and bottom bars and boxes around the normal screen, driven by GMCP, MSDP or TinyFugue variables:
bars, gauges, sparklines, a radar and graphs (`/panel`, `/layout`, [`docs/LAYOUTS.md`](docs/LAYOUTS.md)). `/widget`
arranges the widgets a GMCP+ game offers, as in the picture below: ship status, a tactical scope and command buttons drawn from the
game's own data. Esc Esc always returns you to the input line.

[![A GMCP+ game's widgets around the normal screen: ship status, a tactical scope and command buttons](docs/images/widgets-thumb.webp)](docs/images/widgets.webp)

#### Immersive screens

<a href="docs/images/viewscreen.webp"><img src="docs/images/viewscreen-thumb.webp" align="right" width="300" alt="An immersive graphical bridge viewscreen drawn in the terminal in sub-cell pixels"></a>

A game's graphical GMCP+ screens are drawn in the terminal in sub-cell pixels (block characters, two colours a cell),
with the game's text beside them (the picture is just the viewscreen). It needs UTF-8, 256 or 24-bit colour and about
120 x 36; smaller terminals get character layouts ([`docs/GMCPPLUS-PIXELS.md`](docs/GMCPPLUS-PIXELS.md)).

<br clear="right">

#### Developer tools

`/devtools` opens a Developer Tools panel beside the game, with Console, Network, Events, Elements, Sources, Storage
and Performance views. The Network view shows the telnet options in force and every GMCP message as it arrives, which
is what a game builder wants while writing a GMCP+ screen.

[![The Developer Tools panel beside the game, showing the network view with the telnet options and GMCP messages](docs/images/devtools-thumb.webp)](docs/images/devtools.webp)

#### Mouse

The mouse wheel scrolls the game's text and a drag selects and copies. wpmu takes the mouse from the terminal while
panels, popups or console screens are up; `/set mouse=` decides the rest, and `/help mouse-tmux` covers copying under
tmux.

#### Colour that fits the terminal

24-bit colour, 256 colours, 16 colours or none, chosen from what the terminal reports. Game text is kept readable: a
colour that would not show on your terminal's background is lightened, with its hue, until it reaches
`/set min_contrast` (a WCAG contrast ratio, 4.5 unless set; `3` lifts less, `7` more, `off` paints the game's colours
as sent). Only the screen changes: logs, `/recall`, copied text and attached displays keep what the game sent.
`/set theme=light` for a light terminal that does not say.

## Shared sessions and control

When a wpmu relay is shared (`/relay on`, or `wpmu --headless` with `/set squatter=on`), several clients can look at
one game connection. One of them controls it at a time: its typed input reaches the game, and its scripts send the
automatic lines. The others look. When no client holds control, the relay that owns the connection does, and its own
scripts run.

```
/assume  [session|world]     take control of the foreground session (or the one named)
/release [session|world]     give it back to the relay
/relay who                   who is attached, and who controls each session
```

- Both commands work only when typed at the keyboard, never from a script or remote control.
- While a client other than the relay controls a session, the relay's triggers, timers and hooks for that world do not
  send anything. Lines you type and the aliases they run still go out, and display effects (gag, hilite) still apply.
- A controller must be heard from within 45 seconds, and one that stays silent for 10 minutes loses control. One that
  drops its connection keeps control for its device for 30 seconds, then control returns to the relay.
- You are told, in a `%` line, whenever someone other than your current client changes control. The status line shows
  `CONTROL: another client` (or `an admin`) while the foreground session is not controlled by the relay itself.
- Scripts can react: the `CONTROL` hook fires on every change, and `control()` and `control_mine()` say who controls a
  world's session.
- On a relay that serves several players (`relay_bridge`), the same control is available with `/set relay_control=on`,
  and an administrator can view a player's session, or take control of it, only with a reason and with each step audited.

`/control` is a TinyFugue command and is not used. The details, the timers and the wire frames are in
`docs/SQUATTER-CONTROL.md`.

## History

wpmu keeps each world's scrollback in a file under its data folder (`/set scrollback_store`, on by default;
`scrollback_store_mb` caps the file, 256 MB by default; `--no-buffer` turns it off), so a restart or a crash loses
nothing.

On a relay that serves several players, history on disk is opt-in: `relay_history_spill=on` writes a signed-in
player's game text to files that are sealed with a key per account. The rule for relay history is a rolling window of
the newest lines of each world, so a busy world never pushes out a quiet one, and it is purged when the player closes
the session completely (no other device of the account still attached). A dropped link, a crashed client or a relay
restart is not a close. Trimming a database copy happens as a scheduled maintenance purge, not on every upload. Today
relays bound the disk copy by size (`relay_history_max_bytes`, `relay_history_total_bytes`) and keep lost or orphaned
sessions for `relay_history_max_days` (7 by default); the line window and the purge on close arrive with the cloud
services. Storing history on an account, and reading it from another device, is part of those services too: it is
coming with the cloud services and is not available yet.

## Link compression

A relay can compress the link to a client that asks for it. It is off by default and changes nothing for a client that
does not ask: `/set squatter_zlink=on` on the relay offers it, and a client that has it switched on (the desktop client's
`relayCompression` setting, off by default) gets every frame of 256 bytes or more compressed. It helps on a slow or
metered connection and costs a little processor. It is agreed when the link is made, so reconnect after changing it.
The game's own MCCP is inflated by the relay either way.

## Reader mode

Screen-reader mode changes how wpmu presents the game, never what a game must send. Everything in it is opt-in.

```
wpmu -s                              (or --reader, --reader=on|off|auto)
/set screenreader=on|off|auto        (a /set typed after the start wins)
WPMU_SCREENREADER=on                 (environment)
```

- The setting is `screenreader`: `auto` (the default) turns it on only when the environment names a reader
  (`SCREENREADER=1`, `SCREEN_READER=1` or `EMACSPEAK_DIR` set). wpmu never guesses a reader from the terminal.
  In order: a `/set` typed after the start, the command line, the startup files, then `WPMU_SCREENREADER`.
- Game output is written as plain lines in order and only appended: no redraw, no colours, no panels, no status line, no
  mouse. The input line is one row at the bottom.
- The game is told "screen reader" (MTTS bit 64) by the connection this client opens. Nothing else about you or your
  reader is sent.
- `/status`, `/last [N]`, `/room`, `/vitals` and `/bar` say things on request. `reader_bar` (`once` by default) and
  `reader_collapse` (off by default) tune the command bar and repeated lines.

## Quick start

```
wpmu                       start; type /addworld for the form, then /connect <world>
wpmu host port             or connect straight to an address
go build -o wpmu ./cmd/wpmu && ./wpmu -f -c'/addworld mymud host 4000' mymud      from a source checkout
```

The command-line options follow TinyFugue's: `-L<dir> -f -c<cmd> -n -l -q -v`, then a world name or `host port`.
`/help` lists the topics; the same pages are on the [wiki](https://github.com/waypointmu/wpmu/wiki).

## Install

### Linux: the installer (recommended)

Download `WayPointMU-Setup` from the
[waypointmu-installer releases page](https://github.com/waypointmu/waypointmu-installer/releases) (or
`WayPointMU-Setup.tar.gz`, the same file in a tarball that keeps it executable), make it executable and run it:

    chmod +x WayPointMU-Setup
    ./WayPointMU-Setup

It installs the whole set in one go: wpmu, the WaypointMU desktop client and their signed libraries (the TinyFugue
library, cairn-tf, help, the Object Editor). Run again later it updates, repairs or removes them. It opens a graphical
wizard when you double-click it, a full-screen text wizard when you run it in a terminal, and installs without
questions with `--yes`. It is for Linux x86-64; the releases are betas, so they are marked pre-release. Check the
download against `SHA256SUMS` on the same page (`sha256sum -c SHA256SUMS`). For Windows and macOS the desktop
client has its own installers on the [client's releases](https://github.com/waypointmu/waypointmu-client/releases).

### Just wpmu: the install script

    curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh              # just you (~/bin)
    curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh -s -- --global   # everyone (/usr/local)

The script puts `wpmu` there and a `gtf` symlink beside it (the program's name before the rename), so both
commands work.

Then `/update` checks for a newer version and `/update -y` installs it. See [`docs/INSTALL.md`](docs/INSTALL.md).

## Documentation

The WaypointMU family is introduced at [www.waypointmu.net](https://www.waypointmu.net).

- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) layout, import rules and the merge checklist
- [`docs/PROTOCOLS.md`](docs/PROTOCOLS.md), [`docs/LAYOUTS.md`](docs/LAYOUTS.md), [`docs/GMCPPLUS-PIXELS.md`](docs/GMCPPLUS-PIXELS.md) protocols, panels, graphical screens
- [`docs/SQUATTER.md`](docs/SQUATTER.md), [`docs/SWP-GTF.md`](docs/SWP-GTF.md), [`docs/SQUATTER-CONTROL.md`](docs/SQUATTER-CONTROL.md) the relay and its protocol
- [`docs/DETACH.md`](docs/DETACH.md) detach and come back; [`docs/TMUX-AND-SCREEN.md`](docs/TMUX-AND-SCREEN.md) running wpmu in tmux or screen; [`docs/REMOTE-CONTROL.md`](docs/REMOTE-CONTROL.md) letting a tool on this computer look into a running wpmu
- [`docs/RESTART.md`](docs/RESTART.md), [`docs/INSTALL.md`](docs/INSTALL.md), [`docs/WINDOWS.md`](docs/WINDOWS.md)
- [`docs/DEVELOPING.md`](docs/DEVELOPING.md) building, tests and the compatibility gate; [`docs/COMMAND-STATUS.md`](docs/COMMAND-STATUS.md), [`docs/ENGINE-REQUESTS.md`](docs/ENGINE-REQUESTS.md)

## License and credits

Copyright (C) 2026 Rick Bird. WaypointMU is free software, licensed
GPL-3.0-or-later; see `LICENSE`.

- TinyFugue (GPL-2.0-or-later) is the
  program wpmu is compatible with; wpmu is not affiliated with it. TinyFugue's standard library and manual
  are not compiled into wpmu: they are the `tf-lib` library (unmodified, from
  [waypointmu-libs](https://github.com/waypointmu/waypointmu-libs), see its [`TF-NOTICE.md`](https://github.com/waypointmu/waypointmu-libs/blob/main/tf-lib/files/TF-NOTICE.md)), installed next to the
  binary by the release archive or downloaded with `wpmu --fetch-libs`, and keep their own copyright notices. `/help copyright` shows wpmu's notice first, then TinyFugue's.
- The [PCRE2](https://www.pcre.org/) project, whose regexp semantics the engine's `pcre`
  package follows.
