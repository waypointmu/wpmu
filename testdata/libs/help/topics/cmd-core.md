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

* `/core` was a way to make TinyFugue crash on purpose and leave a core dump for a developer. In WaypointMU it does nothing: it prints nothing and returns 1. `/features core` reports `-core`.
<!-- tui -->
* `/reboot` is another name for `/restart` in both clients. In wpmu it restarts the program in place while keeping connections, and `-y` (TinyFugue's "yes, really") is accepted and changes nothing. In the WaypointMU Client it takes `/restart`'s own words (`-n`, `-f`) and ends the connections the client holds itself; see [[/restart]].
<!-- gui -->
* `/reboot` is another name for `/restart` in both clients. In wpmu it restarts the program in place while keeping connections, and `-y` (TinyFugue's "yes, really") is accepted and changes nothing. In the WaypointMU Client it takes `/restart`'s own words (`-n`, `-f`) and ends the connections the client holds itself; see [[/restart]].
<!-- end -->

<!-- tui -->
## Restarting instead

* wpmu's `/restart` starts a fresh copy of the program and hands it your connections, so you can pick up a new version without logging out. See [[client]].
<!-- gui -->
## Restarting instead

* The WaypointMU Client's `/restart` starts the application again. See [[/restart]].
<!-- end -->

## Reporting a crash

If WaypointMU itself crashes, there is no need for a core dump: see [[Reporting a problem]] for what to send.

## Compatibility

Both are accepted, so scripts that mention them still load. `/core` does not do what it did in TinyFugue; `/reboot` keeps connections only in wpmu.

## See also

[[/quit]], [[/features]], [[Commands that are not supported]]
