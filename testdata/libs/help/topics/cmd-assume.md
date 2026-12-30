---
title: /assume and /release
topics: /assume, /release, control of a session
section: Commands
order: 100
only: tui
---
# /assume and /release

Take control of a game session from the display that holds it, and give it back. They matter when a display, such as the WaypointMU Client, is attached to your [[Remote relay]]: only one of them at a time controls a session, and the others look.

## Usage

```
/assume [session|world]    take control
/release [session|world]   give control back to the relay
```

With no name, they act on the world in front. A name is a world (`/assume Cave`) or one particular session of it (`/assume Cave#2`); the world must be shared by the relay (`/relay on`).

## What control means

* The one that controls is the one whose triggers, timers and hooks may send to the game. While a client controls a session, this wpmu's triggers, timers and hooks stop sending what they would; the lines you type, and the aliases they run, still go.
* Without anyone's say, the relay controls: your scripts run here, as they always did.
* `/relay who` shows who controls each session ([[/relay]]).

## Examples

```
/assume Cave
/release Cave
```

You are told in one line each time: "You have taken control of Cave. Its triggers and timers run here; /release gives it back." and "You have released control of Cave. Control is back with this relay."

## Details

* Type them yourself, at this keyboard. A trigger, a hook, a script or a remote display cannot run them: the line is refused with a notice.
* `/assume` when you already have control says so and returns 1. When another account holds it, it says "control is held by another account" and returns 0.
* `/release` lets go of control this terminal took, and control returns to the relay. When a client holds control it says so and changes nothing: only that client can give it up, and `/assume` takes it from there. It is not held up by anything: control moves first.
* Only operators and admins can hold control; a viewer device never can. This terminal can always take it.
* A name with spaces in it is not taken: use the session name, such as `Cave#2` ([[/connect]]).
* In the script language, `control()` and `control_mine()` tell who controls a world, and the `CONTROL` hook fires when it changes ([[Hooks]]).
* In screen-reader mode a change of who controls a session is said as a plain line ([[Screen-reader mode]]).

## Compatibility

Not TinyFugue commands: a WaypointMU addition.

## See also

[[/relay]], [[Who types]], [[Remote relay]], [[Screen-reader mode]]
