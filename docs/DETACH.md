# Detach and come back

[← wpmu README](../README.md)

On macOS, Linux and FreeBSD the client runs in the background in its own session, and the `wpmu` you started is a
thin doorway that hands it your terminal (as tmux does). Nothing is saved and loaded again: connections,
scrollback, the input line, widgets, scripts and timers are simply still there.

```
/detach [name]            (typed in wpmu) every world goes to the background; the shell prompt returns
wpmu -r [pid|name]        come back; with several in the background it lists them (pid, name, worlds, since)
wpmu -r -d [pid|name]     take it over from the terminal that has it
```

- Closing the window or losing an SSH connection detaches; it does not quit. `/quit` quits.
- `/detach` is the player's own: only a line typed at the keyboard, never a script or remote control. While
  `/attach`ed to an engine it keeps its other meaning and leaves that engine.
- Window size, `Ctrl-Z`/`fg` (`/suspend`; bind it with `/def -b"^Z" = /suspend`), `kill` of the foreground command
  and the exit status behave as with one process. The client carries on while the doorway is stopped.
- Each instance has a socket in `~/.wpmu/run` (the folder is readable by you only, and the other end's user is
  checked). `/restart` keeps the process number, the socket and the terminal.
- One process, as before, with no detaching: `--single` or `WPMU_SINGLE=1`, and by itself with `--headless`, with
  `-c` (`--detachable` overrides), on Windows, or where the data folder's path is too long for a socket.
- Started with `go run`: it detaches and keeps running, but `go run` deletes its program, so that instance cannot
  `/restart`.

Running wpmu inside tmux or GNU screen instead: [TMUX-AND-SCREEN.md](TMUX-AND-SCREEN.md).
