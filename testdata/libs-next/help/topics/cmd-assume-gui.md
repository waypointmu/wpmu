---
title: /assume and /release in the WaypointMU Client
topics: /assume, /release, control of a session
section: Commands
order: 100
only: gui
---
# /assume and /release in the WaypointMU Client

Take control of a game session on a relay, and give it back. Only one client at a time controls a session; the others look. The tab of the session shows who controls it.

## Usage

```
/assume [session|world]
/release [session|world]
/assume -f
```

Type them in the tab of a world held by a relay. With no name they act on that tab's session; a name is a world or one session (`Cave#2`). `-f` is on the web client: it takes control from another client at once instead of asking it.

## What control means

* The client that controls a session is the one whose scripts may send to the game for it. While you control it, the relay does not run the world's game scripts for it.
* When nobody has taken control, the relay controls, and its own scripts run, as before.
* The tab shows who controls: you, another client, an admin, or nobody but the relay. The status line says " CONTROL: ..." when it is not the relay.

## Details

* `/assume` when the relay or nobody holds control gives it to you at once: "You now control this session." When another client holds it, that client is asked to hand it over, and you are told it was asked. When an admin holds it, you take it back at once. On the web, `/assume -f` takes it from another client without asking.
* `/release` gives it back: "You released control. ... controls this session again."
* Type them yourself. A script or a button cannot take or give control.
* In the console, which has no session of its own, they say to open a relay tab and type them there.
* The tab's menu offers the same two steps. On the web a second connection is opened beside the page's own for this; the notices are written into the tab, for example "Session control has returned to your client."
* When someone else controls the session, a web tab is meant to pause the scripts that send to the game for it; that pause works only in builds that have the newer interpreter, and in older ones scripts keep running.
* In Accessibility mode a change of who controls a session is spoken ([[Accessibility mode]]).

## Compatibility

Not TinyFugue commands: a WaypointMU addition.

## See also

[[Accessibility mode]], [[/connect]], [[/listsockets]]
