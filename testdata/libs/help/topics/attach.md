---
title: Attaching to a headless wpmu
topics: attach, /attach, attach-suspend, headless-heads, headless_display, ext.head
section: Remote access
order: 15
only: tui
---
# Attaching to a headless wpmu

`wpmu --headless` keeps your game connections running with no terminal at all. Any number of
displays (heads) can attach to it, see every session, type into them and leave again; the
connections never notice. A head is the WaypointMU Client's window or another wpmu.

## Serving heads

Run the engine with the squatter on, in its startup file:

    /set squatter=on

and make a pairing code for each device with `/pair operator` (a viewer can watch but not type; an
admin may also run `/commands`). See [[Pairing devices]].

A headless engine has no screen to show `/pair`'s code on, so make it from another shell on the
same machine:

    wpmu --pair [viewer | operator | admin] [--dir <squatter_dir>]

It prints the one-time code, the TLS fingerprint and the address to pair with, and exits; the
running engine accepts the code at once (codes live in the squatter folder, `~/.wpmu/squatter`
unless `squatter_dir` says otherwise). The role defaults to `%squatter_pair_role`. The headless
log (`~/.wpmu/logs/headless.log`) says where the squatter listens, with its fingerprint, once it
starts. The code is a secret: it is shown only on the terminal that ran `wpmu --pair`.

In the WaypointMU Client, pair from the Squatters dialog (the cloud button, or Session >
Squatters...): type `wpmu`, the host, port 10328 and the code, then compare the fingerprint it shows
with the one `wpmu --pair` printed before trusting it.

A head that speaks SWP's `ext.head`
extension gets everything a window in the same process would: the session text from the engine's
scrollback (with what it missed replayed when it comes back), the CMCP screens and other widget
trees, each world's window layout, and its keys, clicks and window size go back to the engine.

A headless engine has no screen of its own, so scripts that ask what the display can do
(`wpmu.display()`) are told about the attached head. Until one has attached, `%headless_display`
decides: `gui` (the default: CMCP games get their graphical screens, ready for the first window),
`tui`, or `headless` (no screens).

## What the game is told

The engine holds the one game connection for every display, so it describes the displays, not
itself (any wpmu with `squatter=on` does the same, its own terminal counted as one display):

- **CMCP**: the client announcement says `squatter` and lists each display; what the game may send
  is what the richest display can show (a GUI's graphical screens, its widgets, sound). It is
  announced again whenever a display attaches, leaves or changes. Each display draws what it can
  and simplifies the rest. With none attached, `%headless_display` is announced.
- **Colours and terminal type**: told once, when the game connects, as the most any display may
  need (`%squatter_caps`, default `ceiling`: truecolor). Each display then shows the nearest colours
  it has: a GUI the exact ones, a 256-colour terminal the nearest of its 256, a 16-colour one the
  nearest of 16. Set `squatter_caps=tui` (or `host`) for a game that misbehaves.
- **Window size**: `%squatter_naws` picks whose width the game is told.
- **Window layout**: each display keeps its own: panels you move, dock, tab or hide on one display
  stay where they were on the others, and the engine remembers each display's layout of each world
  for the next time that device attaches. `^X` keys and `/winnav` act on the display you press them
  on. Panels asking for attention show on every display.
- **Sound**: game sounds go to the displays that play sound (the WaypointMU Client), never to a
  terminal.

A head that falls behind is resynced, never dropped: the engine throws away what it had queued for
it, and the head attaches again from the last line it holds.

## Attaching from wpmu

    /attach host[:port] [code]

connects to the engine at host (port 10328 by default) as this device, with the pairing code the
first time. Each session the engine holds appears here as a world named `world@host`: switch to it
with `/fg`, and what you type there goes to the game through the engine. `/dc` in such a world asks
the engine to close that game connection.

| Command | What it does |
|---|---|
| `/attach host[:port] [code]` | attach (the code only the first time) |
| `/attach -l 127.0.0.1:port` | attach without TLS, to this machine only |
| `/attach suspend` | detach every session but stay connected: they keep running in the engine |
| `/attach resume` | attach again; what you missed is replayed |
| `/attach status` | the link: attached, detached or unreachable, and why |
| `/detach` (or `/attach detach`) | leave; the sessions keep running in the engine |

`/detach` does this only while you are attached. Otherwise it puts your own wpmu in the background: [[/detach and wpmu -r]].

A link that is lost becomes unreachable and is retried by itself; `/attach resume` retries at once.

## Opening worlds on the relay

The engine you attached to is your **relay**, named by the host you gave `/attach` (`127.0.0.1`
above). `/connect -r` opens a world there instead of here; it keeps running there when this wpmu
quits:

    /connect -r 127.0.0.1 mud.example.org 4000
    /connect -r mud.example.org 4000     (no relay named: the one you are attached to)
    /connect -r Cave                     (a world defined here, or the relay's own)

`/set connect_via=` and the relay's name makes a plain `/connect` open new worlds there (empty, the
default, keeps them here); `/connect -L` always opens here. `/rconnect` and `/lconnect` are short for
`/connect -r` and `/connect -L`. See [[/connect]], "Relays".

Commands you type in an attached world run here in wpmu, as in any world: `/connect`, `/def` and the
rest act on this wpmu. Only game text goes to the relay.

## Security

The connection is TLS with the engine's certificate pinned: the first `/attach` to an address shows
its fingerprint and keeps it in `~/.wpmu/attach/known_engines`; a later certificate that does not
match is refused before anything is sent. This wpmu's device key is `~/.wpmu/attach/device.key`
(readable by you only); it signs a fresh challenge on every connect and never leaves the machine.
The pairing code is used once. Plain connections are refused except to this machine with `-l`.

What wpmu shows of an attached session is its text; the CMCP screens of attached sessions are drawn
by the WaypointMU Client.
