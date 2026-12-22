---
title: Signals
topics: signals, interrupt, hangup, sigwinch
section: Scripting language
order: 250
---
# Signals

On Unix-like systems (Linux, macOS, the BSDs) the operating system talks to running programs with **signals**: "you were interrupted",
"your terminal went away", "your window changed size", "please stop". This page explains which signals matter to WaypointMU and what each
client does with them. On Windows there are no signals as such, but the same events exist and are handled as described.

## The interrupt key and suspending

wpmu puts your terminal in raw mode, so the keys that would normally send a signal are ordinary keys:

* **Ctrl-C** does not interrupt or quit wpmu. It is a key like any other, unbound by default, so a stray Ctrl-C never drops your
  connections. Bind it if you want it to do something: `/bind ^C = /dokey dline` clears the input line.
* **Ctrl-Z** does not stop wpmu either. To get back to your shell for a moment, use `/suspend`, or bind the key yourself:
  `/bind ^Z = /suspend`. Type `fg` in the shell to come back; wpmu redraws. Your connections stay open meanwhile, and a wpmu that can detach
  keeps running while you are away (wpmu: `/help reattach`).
* **Ctrl-\\** is also just a key.

On Windows, Ctrl-C is likewise a key; Ctrl-Break and closing the console window end wpmu.

To quit, use `/quit` (see [[/quit]]). See [[Key bindings in scripts]] and [[/bind and /unbind]] for binding keys.

## Window size changes (SIGWINCH)

When you resize the terminal, wpmu is told at once. It lays the screen out again at the new size, tells every connected game your new
width and height (if the game asked for it, through the telnet NAWS option), and fires the `RESIZE` hook with the new columns and lines:

```
/def -hRESIZE note_size = /echo Now %1 columns by %2 lines.
```

The WaypointMU Client fires `RESIZE` the same way when its output area changes size. `columns()` and `lines()` give the
current size at any time (see [[Screen and status functions]]).

## Hangup and terminate (SIGHUP, SIGTERM)

A hangup arrives when the terminal wpmu runs in is closed, or the network connection to a remote shell drops. wpmu then goes to the
background and keeps your connections: come back with `wpmu -r` (wpmu: `/help reattach`). A terminate signal is the polite "please
stop" from `kill` or from the system shutting down; wpmu quits.

A wpmu that cannot detach (`--single`, or started with `-c`) ends at once on either signal, and its connections to games close. When wpmu runs without a screen (`wpmu --headless`), SIGINT and SIGTERM stop it
cleanly, as `/quit` does.

The hook events `SIGHUP`, `SIGTERM`, `SIGUSR1` and `SIGUSR2` exist so that scripts which define them still load, but neither client fires
them: you cannot catch these signals from a script.

## Sending a signal: /signal

tf-lib's `/signal name` sends a signal to the client's own process, using the shell's `kill` command:

| Command | Effect |
|---|---|
| `/signal` | lists the signal names the system knows |
| `/signal HUP` | sends SIGHUP to the client itself |

In a wpmu that can detach, `/signal HUP` does nothing and `/signal TERM` quits. In one that cannot, and for `/signal USR1` and the like,
the signal ends the program. `/signal` is
kept for TinyFugue scripts; you will rarely want it. See [[/signal]].

## The WaypointMU Client

The desktop app has no terminal, so interrupt, suspend and hangup do not apply. Closing its window or quitting from the menu is the way to
stop it; the system's own shutdown ends it as it ends any app.

## Compatibility

TinyFugue catches the interrupt key and asks what to do, suspends on Ctrl-Z, and fires the `SIGHUP`, `SIGTERM`, `SIGUSR1` and `SIGUSR2`
hooks. WaypointMU treats Ctrl-C and Ctrl-Z as ordinary keys and does not fire the signal hooks. `/suspend`, the `RESIZE` hook and
`/signal` work as in TinyFugue.

## See also

[[Hooks]], [[/suspend]], [[/quit]], [[/signal]], [[Key bindings in scripts]], [[Screen and status functions]]
