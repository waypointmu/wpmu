---
title: Who types
topics: squatter-control, relay-control, control, remotecontrol
section: Remote access
order: 60
only: tui
---
# Who types

When the [[Remote relay]] is shared (`/relay on`), several displays can look at one game connection. One of them at a time **controls** it: its typed lines and its replies to the game's telnet questions reach the game, and its scripts send the automatic lines (triggers, timers, hooks). The others look. `/relay who` has a Control section that says who controls each session.

## Levels

Per session a display is in the background (not looking), viewing (looking, receiving the stream) or in control. `/assume` steps up and `/release` steps down ([[/assume and /release]]).

* Only operators and admins can hold control. A viewer device never can.
* This terminal can always take control, so a lock never traps the person at the keyboard.
* When no display holds control, the relay controls: on a single-user relay your scripts run here, as they always did. Typing here does not take control by itself; `/assume` does.
* The status line says CONTROL: another client, an admin, or this terminal (taken with /assume), whenever the relay itself does not control the foreground session.

## When control moves

* A controller must be heard from within 45 seconds, and one that stays attached but silent for 10 minutes loses control. Control then returns to the relay.
* A controller whose connection drops keeps control for 30 seconds, so a flaky link does not lose it. If the same device returns in time it has control again, silently.
* The same account can take control from another of its own devices. An admin can take it from a non-admin. Anyone else who asks while it is held is refused and the controller is told someone asked.
* `/restart` carries who controls with it, with no false "stopped answering" notice ([[Restarting without dropping connections]]).

On a relay that serves several players (the public relay) this is off unless the operator turns on `relay_control`: [[Control on a public relay]].

## What you are told

Whenever someone other than the player's current display changes a session's level, the player gets a `%` line, for example "Relay1 has assumed control of your session." or "Session control has returned to your client." The wording never names a device. Nobody is told about their own act. The notices are records written by the relay, not game text, so a game cannot forge one, and they are kept with the session's history.

## Scripts

While a display other than this terminal controls a session, this wpmu does not send the lines its triggers, timers and hooks would send for that world. A line you typed, and the aliases it runs, still go out, and gag, hilite and substitution still apply. The pause ends when control comes back.

The `CONTROL` hook fires on every change ([[Hooks]]); `control()` and `control_mine()` say who controls a world.

## Admin view and take-control

On a relay with accounts, an administrator the operator has allowed can look at a player's session, and take control of it, but only with a reason of at least 3 characters, and only after the platform's audit record was written: if it cannot be written, nothing is shown or done. The player is told of each step and can always take control back. Ending the view or giving control back is never held up: it happens first and is recorded afterwards.

## Limiting what a remote display can do

* give a device the viewer role (`/relay pair viewer`) so it cannot type: [[Pairing devices]]
* give it the operator role so it can type but not run commands
* set `squatter_commands=off` so nothing a remote sends runs as a command
* `/relay kick <device>` to disconnect one

The older modes (ask, polite, takeover, watch) and the commands `/allow`, `/deny` and `/takeback` do not exist. See [[Relay security]] and [[Relay settings]].
