---
title: /core and /reboot
topics: /core, /reboot
section: Commands
order: 100
---
# /core and /reboot

Two TinyFugue debugging and maintenance commands that WaypointMU keeps only so old scripts load without errors.

## Usage

```
/core
/reboot [-y]
```

## What they do here

* `/core` was a way to make TinyFugue crash on purpose and leave a core dump for a developer. In both WaypointMU clients it does nothing: it prints nothing and returns 1. `/features core` reports `-core`.
* `/reboot` restarts the program in place while keeping connections. In wpmu it is the same as `/restart`; `-y` is accepted and changes nothing. The WaypointMU Client does not support it: it prints `/reboot: not supported by this client` and returns 0, and any argument other than `-y` is an error.

## Restarting instead

* wpmu has its own `/restart`, which starts a fresh copy of the program and hands it your connections, so you can pick up a new version without logging out. See [[client]].
* In the WaypointMU Client, quit and start the application again.

## Reporting a crash

If WaypointMU itself crashes, there is no need for a core dump: see [[Reporting a problem]] for what to send.

## Compatibility

Both are accepted, so scripts that mention them still load. `/core` does not do what it did in TinyFugue; `/reboot` does only in wpmu.

## See also

[[/quit]], [[/features]], [[Commands that are not supported]]
