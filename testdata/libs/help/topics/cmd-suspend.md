---
title: /suspend
topics: /suspend
section: Commands
order: 100
---
# /suspend

Put wpmu in the background and return to the shell you started it from, the way Ctrl-Z does for other terminal programs.

## Usage

```
/suspend
```

## Examples

```
/suspend
```

Back at the shell, type `fg` to return; the screen is redrawn as it was.

## Details

* wpmu puts your terminal back to normal and gives you the shell. A wpmu that can detach keeps running meanwhile, with its connections and timers (wpmu: `/help reattach`). One that cannot (`--single`, `-c`) stops: it reads nothing, so games may disconnect you if you stay away too long.
* When you resume it (`fg`), wpmu takes the terminal again, checks its size and redraws the screen.
* It works in wpmu on macOS, Linux and other Unix systems run from a shell with job control. On Windows, in `--headless` mode, and in the WaypointMU Client (a window cannot be suspended) it prints `/suspend: not supported by this terminal` and does nothing.
* To make Ctrl-Z do this, bind it: `/bind ^Z = /suspend`.

## Compatibility

TinyFugue-compatible on Unix terminals.

## See also

[[/quit]], [[/bind and /unbind]], [[Signals]]
