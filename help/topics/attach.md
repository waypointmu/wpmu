---
title: Attaching to a headless wpmu
topics: attach, /attach, detach, /detach, attach-suspend, headless-heads, headless_display, ext.head
section: Remote access
order: 15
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
(`wpmu.display()`, CMCP's client announcement) are told about the attached head. Until one has
attached, `%headless_display` decides: `gui` (the default: CMCP games get their graphical screens,
ready for the first window), `tui`, or `headless` (no screens).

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

A link that is lost becomes unreachable and is retried by itself; `/attach resume` retries at once.

## Security

The connection is TLS with the engine's certificate pinned: the first `/attach` to an address shows
its fingerprint and keeps it in `~/.wpmu/attach/known_engines`; a later certificate that does not
match is refused before anything is sent. This wpmu's device key is `~/.wpmu/attach/device.key`
(readable by you only); it signs a fresh challenge on every connect and never leaves the machine.
The pairing code is used once. Plain connections are refused except to this machine with `-l`.

What wpmu shows of an attached session is its text; the CMCP screens of attached sessions are drawn
by the WaypointMU Client.
