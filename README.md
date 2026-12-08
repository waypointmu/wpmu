# WaypointMU (wpmu)

WaypointMU (`wpmu`) is a terminal MU* client written in Go. It is TinyFugue-compatible: it reads and runs
TinyFugue scripts and library files, but it is its own program, not TinyFugue, and is not made or endorsed by
the TinyFugue authors. It is built on the shared scripting engine
[gtfparser](https://github.com/waypointmu/gtfparser).

- A screen laid out like TinyFugue's (output window, status line, input window), the same default key bindings
  (TinyFugue's own `kbbind.tf` runs unmodified), and TinyFugue's commands (the gtfparser engine implements them).
- Telnet with GMCP, MSDP, MSSP, MCCP2, NAWS, TTYPE/MTTS, CHARSET, EOR/GA, TLS.
- Sessions that outlive the screen: `wpmu --headless` (with `/set squatter=on`) holds the game connections and
  serves displays over SWP's `ext.head`: the WaypointMU Client's window, or another wpmu with
  `/attach host[:port] [code]`, `/attach suspend`, `/attach resume`, `/detach`. Displays come and go; the
  connections stay. TLS with a pinned certificate, device keys and one-time pairing codes (`/help attach`).
- `/detach` puts the whole client in the background and gives you the shell back; `wpmu -r` brings it back, on
  this terminal or another (see "Detach and come back" below).
- Game text is kept readable: a colour that would not show on your terminal's background (black or navy on a
  dark one) is painted lighter, with its hue, until it reaches `/set min_contrast` (a WCAG contrast ratio,
  4.5 unless set; `3` lifts less, `7` more, `off` paints the game's colours as sent). Only the screen changes:
  logs, `/recall`, copied text and attached displays keep what the game sent. The background is the one your
  terminal reports, else dark (`/set theme=light` for a light terminal that does not say). Colours on an
  explicit background are measured against that one; block and braille art is left alone.
- A game's graphical GMCP+ screens look like the desktop client's: where a view's layout is drawn art, the
  terminal paints the same layout in sub-cell pixels (block characters, two colours a cell) and writes the words
  in its own characters; the game text is the real text window inside the screen's frame. It needs UTF-8, 256 or
  24-bit colour, and about 120 x 36; smaller terminals get the character layouts. `/set gmcpplus_pixels` is
  `auto` (default), `off`, `quadrant`, `sextant` or `octant`; `/set gmcpplus_ink` (`auto`, `font`, `exact`) says
  whether block characters fill the cell (Apple Terminal's do not: `auto` knows). See `docs/GMCPPLUS-PIXELS.md`.
- Panels and layouts (HP bars, sidebars) driven by GMCP/MSDP/TF variables: `docs/LAYOUTS.md`. Try the demos right away (they ship with wpmu and load themselves): `/layoutdemo` for a guided tour of panels and canvases, `/lcars` for a TNG-style bridge console.

```
go build ./cmd/wpmu && ./wpmu -f -c'/addworld mymud host 4000' mymud
```

The command-line options follow TinyFugue's: `-L<dir> -f -c<cmd> -n -l -q -v`, then a world name or `host port`.

Docs: `docs/ARCHITECTURE.md` (layout, import rules, merge checklist), `docs/PROTOCOLS.md`,
`docs/LAYOUTS.md`, `docs/COMMAND-STATUS.md`, `docs/ENGINE-REQUESTS.md` (open requests to the engine).

Tests: `GOWORK=off go test ./...`. Against real tf: `python3 scripts/compare_tf.py`
(needs `TF_REF`/`TF_LIB`, see `scripts/env.sh`; `conn-*` scenarios drive both clients against local TCP
servers the harness starts; `TF_CACHE=dir` reuses real-tf screens between runs). Against the local Evennia test game:
`python3 scripts/e2e_evennia.py` (skipped when it is not running); remote attach end to end (a headless engine,
two GUI heads, CMCP screen, suspend and resume): `GTF_LIVE=127.0.0.1:4101 GOWORK=off go test ./internal/client -run TestHeadlessAttachLive`.

## Detach and come back

On macOS, Linux and FreeBSD the client runs in the background in its own session, and the `wpmu` you started is a
thin doorway that hands it your terminal (as tmux does). Nothing is saved and loaded again: connections,
scrollback, the input line, widgets, scripts and timers are simply still there.

```
/detach [name]            (typed in wpmu) every world goes to the background; the shell prompt returns
wpmu -r [pid|name]        come back; with several in the background it lists them (pid, name, worlds, since)
wpmu -r -d [pid|name]     take it over from the terminal that has it
```

- Closing the window or losing an SSH connection detaches; it does not quit. `/quit` quits.
- `/detach` is the player's own: only a line typed at the keyboard, never a script or remote control. While
  `/attach`ed to an engine it keeps its other meaning and leaves that engine.
- Window size, `Ctrl-Z`/`fg` (`/suspend`; bind it with `/def -b"^Z" = /suspend`), `kill` of the foreground command
  and the exit status behave as with one process. The client carries on while the doorway is stopped.
- Each instance has a socket in `~/.wpmu/run` (the folder is readable by you only, and the other end's user is
  checked). `/restart` keeps the process number, the socket and the terminal.
- One process, as before, with no detaching: `--single` or `WPMU_SINGLE=1`, and by itself with `--headless`, with
  `-c` (`--detachable` overrides), on Windows, or where the data folder's path is too long for a socket.
- Started with `go run`: it detaches and keeps running, but `go run` deletes its program, so that instance cannot
  `/restart`.

### Remote control of a running wpmu

```
wpmu --remote-inspect instance=<pid|name>     let a tool on this computer (Claude Code) look into it
wpmu --remote-act     instance=<pid|name>     ... and act in it
wpmu --remote-off     instance=<pid|name>
```

`--remote-port N` chooses the port; without it the first free one from 47701 is taken. It prints the URL, the token
file and the `claude mcp add` line, and works while the instance is detached (the screen keeps the last window
size). You confirm it by typing `yes` at that terminal. Requests from anything a wpmu started (`/sh`, `/quote !`,
a pipe, a script) are refused. wpmu shows `REMOTE` on its status line, and says so when you come back. This does
not protect against a program of your own user that sets out to hide where it came from: that program can already
read your files.

## Install

    curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh              # just you (~/bin)
    curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh -s -- --global   # everyone (/usr/local)

The installer puts `wpmu` there and a `gtf` symlink beside it (the program's name before the rename), so both
commands work.

Then `/update` checks for a newer version and `/update -y` installs it. See `docs/INSTALL.md`.

## Building

Needs Go 1.27 or newer.

    go build -o wpmu ./cmd/wpmu      # or: make build / make run

Speech to text is only in the WaypointMU Client: wpmu never sets the `wpmu_speech` build tag (waypointmu's design
doc 18), links no recognizer, and `/speech` says so.

wpmu imports the shared engine module github.com/waypointmu/waypointmu (its connection stack is
`waypointmu/net`) at a tagged release. To change both at once, use a `go.work` listing both checkouts.

The scripting engine is a separate module, [gtfparser](https://github.com/waypointmu/gtfparser), pulled in as a
normal dependency (pinned in `go.mod`). To work on both repositories at once, a git-ignored `go.work`
(`use ( . ../gtfparser )` with a sibling checkout) gives one compile with engine edits seen immediately. Any change
the client needs in the scripting engine is made in the engine repository, not here.

## Compatibility gate

wpmu must behave like gtf at commit `dc4b40a`, the client as it was when the WaypointMU overhaul started. `make compat` runs every case in `testdata/compat/cases` and compares it with goldens recorded from that baseline; intended differences are listed in `testdata/compat/deviations.txt`. See `testdata/compat/README.md`.

## License and credits

Copyright (C) 2026 Rick Bird. WaypointMU is free software, licensed
GPL-3.0-or-later; see `LICENSE`.

- TinyFugue (GPL-2.0-or-later) is the
  program wpmu is compatible with; wpmu is not affiliated with it. TinyFugue's standard library and manual
  are not compiled into wpmu: they are the `tf-lib` library (unmodified, from
  [waypointmu-libs](https://github.com/waypointmu/waypointmu-libs), see its `TF-NOTICE.md`), installed next to the
  binary by the release archive or downloaded with `wpmu --fetch-libs`, and keep their own copyright notices. `/help copyright` shows wpmu's notice first, then TinyFugue's.
- The [PCRE2](https://www.pcre.org/) project, whose regexp semantics the engine's `pcre`
  package follows.
