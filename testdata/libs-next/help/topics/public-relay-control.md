---
title: Control on a public relay
topics: relay_control, relay_control_lease, relay_control_grace, relay_control_idle, public relay control
section: Remote access
order: 95
only: tui
---
# Control on a public relay

A public relay (a wpmu run with `--headless -f` and a relay file, serving browsers and clients for many players) can let a signed-in player have several windows on one game and let only one of them type and answer the game at a time. This page is for the person who runs the relay. These are ordinary variables, set in the relay file with `/set`.

## Settings

| variable | default | meaning |
|---|---|---|
| `relay_control` | off | `on` turns control on |
| `relay_control_lease` | 45 | seconds a controller may go unheard before control returns (5 to 3600) |
| `relay_control_grace` | 30 | seconds a controller whose window dropped keeps control for its device (0 to 3600) |
| `relay_control_idle` | 600 | seconds a window that is attached but silent keeps control; 0 never takes it back (0 to 604800) |

A value out of range or not a number prints a warning and keeps the default. With `relay_control` off, the relay behaves as before: the first full window controls, the next takes over when it leaves, and no control request is accepted.

## What it does

* Only a signed-in player's own windows are covered. A guest's game never has control or history.
* One window controls the game; the others look. What the controller types, and its answers to the game's terminal questions, reach the game; nobody else's do. A window asks for control, takes it, is given it, or gives it up; every change goes to each window that understands control, and a window that asked for notices gets a line saying who has control now.
* A controller must be heard from within `relay_control_lease`: its keepalive, activity or typing renews it. A window that is attached but silent loses control after `relay_control_idle`. A window that dropped keeps control for its device for `relay_control_grace`, so a reload does not hand the game away. Then control goes to the relay, which has no scripts of its own for a player, so no window answers the game's questions until one takes control.
* The last control changes are kept with the session and survive a restart of the relay; a restart carries the controller, so it does not cause a false "your client stopped answering" notice.
* An administrator may also look at a player's session, and with the right to, take control, when `relay_control` is on, the relay signs players in through a sign-in server, and an audit map is declared (`/relaymap -w ... audit ...`, [[/relaymap]]). Every such step is first recorded by the audit call and is refused when that fails.

## See also

[[Who types]], [[/relaymap]], [[Relay history on a public relay]]
