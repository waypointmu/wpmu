---
title: Restarting without dropping connections
topics: gtf-restart, restart, /restart, wpmu-restart
section: Using the client
order: 60
only: tui
---
# Restarting without dropping connections

`/restart` replaces the running wpmu with a fresh start of the same program file while your game connections stay open. The game does not see a disconnect, and the screen looks the same afterwards. Use it after an update, or just to start from a clean process.

```
/restart          restart; refuses if a connection
                  could not be carried
/restart -n       only say what would be carried and what would end
/restart -f       restart anyway; what cannot be
                  carried is reconnected
/restart --full   start from scratch: keep nothing
```

`/reboot`, TinyFugue's name for it, does the same (`-y` is accepted and changes nothing).

`/restart --full` is a complete fresh start, as if you had quit and started wpmu again with the same options: no connection, typed macro, variable, timer, jail or screen is carried over, and your startup files run again. With a game connected it refuses; `/restart --full -f` closes the connections and restarts. It deletes and changes none of your files (worlds, settings, scripts, logs).

`/update -y -r` installs a new version and restarts into it in one step — [[Updating wpmu]].

## What is kept

* every connection that is fully established, plain or TLS, with its telnet state, compression and any half-received line;
* the text of every world's window, with colours, the pager state and the line you were typing, together with your input history;
* which world is in front, the status line, and your variables, macros, triggers, hooks, key bindings, worlds, running timers (`/repeat`, `/at`) and limits;
* your panels and layouts, and the existing size of canvases;
* dead sockets, with their windows;
* your `/worldset` settings, and `/scripts off`;
* when you started wpmu so that it can detach, its process number and name for `wpmu -r` ([[/detach and wpmu -r]]);
* the [[Remote relay]]: its listening socket, its sessions with their scrollback, and the devices that are connected stay connected, with no new pairing and the same fingerprint. Who controls each session ([[/assume and /release]]) is kept too, without a notice, and the relay's own state, such as the control of a public relay's players, carries on;
* what you declared with [[/relaymap]]: the declarations, as you typed them, are made again by the new program. A secret in a `-k` variable is not copied a second time; the variable comes back with your other variables.

Scripts start afresh: the packages of the carried worlds run again, and so do the files you loaded with `/loadlua` or `/loadjs`, but what their Lua and JavaScript held in memory is gone.


## What is not kept

* Connections that are still being set up, and a few TLS connections that cannot be carried over (TLS 1.2 with a non-AEAD cipher, or a connection that renegotiated). `/restart` refuses and tells you which, and `/restart -f` closes them and connects the world again by itself, printing "Reconnecting ... after /restart" in its window. The game sees a normal disconnect and a new login.
* What a relay map had kept or fetched (`/relaymap`): the maps are declared again but start empty, and fill with the first lookups.
* The pixels of canvases: the canvas exists again, empty, until a script draws on it.
* A device of the [[Remote relay]] whose connection cannot be carried (TLS 1.2 with a non-AEAD cipher, or one that renegotiated): it reconnects by itself and carries on from the last line it had. `/restart` does not refuse for it.
* Open pipes and the stack of macros being run.
* Remote control you turned on with [[/remote]]. What wpmu was started with comes back, less what you had turned off.
* **Library files are not run again.** The new program's copy of the standard library does not replace macros the old process already loaded. If the new version changed the library, `/load` the file or quit and start wpmu again.

## If something goes wrong

wpmu first tries the restart on the side: it starts the new program as a test copy, which restores everything and reports back without touching a connection. If the test copy fails, hangs (10 seconds by default) or complains, wpmu kills it, takes everything back and says why (`% /restart: ...; wpmu keeps running`). Nothing on your terminal changed. Set `WPMU_RESTART_TIMEOUT` (for example `20s`) if a big session needs more time.

The hand-over is a file named `~/.wpmu/restart-<pid>.state` that only you can read. It contains live connection keys and your world passwords, so wpmu deletes it as soon as it has been read, or when the restart is rolled back.

`/restart` works where wpmu can run a program in place (Linux, macOS and other Unix systems). It is not available on Windows, which cannot hand open connections and the console to a new program: there `/restart` (and `/update -r`) says that it is not supported and changes nothing. Quit and start wpmu again instead; the game sees a disconnect.

See also: [[Updating wpmu]], [[Worlds]].
