---
title: /signal
topics: /signal
section: Commands
order: 100
---
# /signal

Send a Unix signal to WaypointMU's own process, or list the signal names your system knows.

## Usage

```
/signal [name]
```

## Examples

List the signal names (one long line, shortened here):

```
/signal
HUP INT QUIT ILL TRAP ABRT EMT FPE KILL BUS SEGV ... USR1 USR2
```

Make wpmu check the terminal size and redraw, as if the window had been resized:

```
/signal WINCH
```

## Details

* `/signal` is a library command: it runs the shell's `kill` command on WaypointMU's process id (`getpid()`), so the list and the names come from your system.
* What a signal does depends on the signal and the client. Most (`TERM`, `HUP`, `USR1` and others) end the program at once, without the tidy shutdown `/quit` gives. `STOP` freezes it without restoring the terminal; prefer [[/suspend]]. In `wpmu --headless`, `INT` and `TERM` stop it cleanly.
* Like any shell command it is refused after `/restrict shell`.
* On Windows there is usually no `kill` command, so `/signal` reports a shell error.

## Compatibility

TinyFugue-compatible.

## See also

[[Signals]], [[/suspend]], [[/sh and /sys]], [[System functions]]
