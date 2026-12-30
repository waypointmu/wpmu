---
title: /detach and wpmu -r
topics: /detach, detach, reattach, wpmu -r, background, instances
section: Using the client
order: 65
only: tui
---
# /detach and wpmu -r

Put the whole of wpmu, every world, in the background and get your shell back. Come back to it later from the same terminal or another one. Connections, scrollback, the line you were typing, scripts and timers stay as they are.

## Usage

```
/detach [name]            in wpmu: go to the background
wpmu -r [pid|name]        in a shell: come back
wpmu -r -d [pid|name]     take it over from the terminal that has it
```

`/detach` prints the command that brings you back. Closing the terminal window, or losing an SSH connection, does the same as `/detach`: wpmu carries on without a terminal.

## Coming back

With one wpmu in the background, `wpmu -r` is enough. With several, it lists them with their process number, name, state, since when and their worlds; add the number or the name. When another terminal has the one you ask for, wpmu says which; `-d` takes it over.

## Details

* `/detach` works only as a line you type: no macro, trigger or script can take your terminal away.
* A name has 1 to 32 letters, digits, `_`, `.` or `-`, and is not a number. No two running copies share one.
* `/quit` ends wpmu and its connections, as always.
* Ctrl-Z gives you the shell while wpmu keeps running; `fg` brings it back.
* `/restart` keeps the process number and the name.
* While you are attached to a headless wpmu with `/attach`, `/detach` leaves that engine instead: [[Attaching to a headless wpmu]].
* The same running copy can have remote control switched on from outside: [[/remote]].

## When it is not available

wpmu runs as one process, which cannot detach, with `--single` (or with the variable `WPMU_SINGLE` set), with `--headless`, with `-c` (add `--detachable` to detach all the same), and on Windows. `/detach` then says why.

## See also

[[Restarting without dropping connections]], [[Command line and environment]], [[Remote relay]]
