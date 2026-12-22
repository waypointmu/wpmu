---
title: Command line and environment
topics: gtf-options, gtf-environment, gtf-command-line, environment-gtf, wpmu-options, wpmu-environment, wpmu-command-line
section: Reference
order: 30
only: tui
---
# Command line and environment

```
wpmu [-L<dir>] [-f] [-c<cmd>] [-nlq] [-v] [world | host port]
wpmu --update [-y] [-channel=stable|prerelease]
wpmu -r [-d] [pid|name]
```

| option | meaning |
|---|---|
| `world` | connect to this saved world when the start is finished |
| `host port` | connect to this address, as `/connect host port` does |
| `-L<dir>` | use `<dir>` as the TinyFugue library folder instead of the installed or built-in one |
| `-f` | do not load your startup file (`~/.tfrc` and its alternatives) |
| `-c<cmd>` | run a command at startup, after your startup file; repeat the option for more commands |
| `-n` | do not connect automatically |
| `--no-buffer` | keep no scrollback on disk — [[Kept scrollback]] |
| `-l` | no automatic login |
| `-r` | come back to a wpmu in the background; `-d` takes it over from the terminal that has it — [[/detach and wpmu -r]] |
| `-s`, `--reader[=on\|off\|auto]` | screen-reader mode, on, off or by the environment — [[Screen-reader mode]] |
| `--single` | run as one process, which cannot detach |
| `--detachable` | allow `/detach` although `-c` was given |
| `--remote-inspect`, `--remote-act` | start with remote control on — [[/remote]] |
| `-q` | quiet login (hides the first lines of the server's output while logging in) |
| `-v`, `--version` | print the version and exit |
| `-h`, `--help` | print the usage and exit |
| `--update` | check for a newer version from a shell; with `-y` install it — [[Updating wpmu]] |

The letters `n`, `l` and `q` can be combined (`-nq`). wpmu must be run in a terminal: with its input or output redirected it exits with "standard input and output must be a terminal". An option it does not know stops it with a message and the usage line.

```
wpmu -n -c'/layout use sidebar'  no connection, the sidebar layout
wpmu -c'/set more=on' mymud      set one thing, then connect
```

## Environment variables

| variable | effect |
|---|---|
| `HOME` | where `~/.tfrc`, `~/.wpmurc` and `~/.wpmu` are |
| `WPMU_HOME` | another data folder instead of `~/.wpmu` (or `%APPDATA%\WaypointMU`), for a portable copy or tests |
| `APPDATA`, `USERPROFILE` | on Windows: the data folder is `%APPDATA%\WaypointMU`; TinyFugue's `.tfrc` is looked for in `%USERPROFILE%` |
| `TERM` | your terminal type; wpmu tells games about it (it is also the variable `%TERM` inside wpmu) |
| `WPMU_LIBDIR` | the first place wpmu looks for an installed library — [[Installing wpmu]] |
| `WPMU_NO_UPDATE_CHECK` | set to `1` to switch off the daily update check for that run |
| `WPMU_HELP` | another folder to read the help topics from, instead of the installed help library |
| `WPMU_DIAGLOG` | the diagnostics log level a run starts with, so it logs from its first moment (the levels are in [[/diaglog]]) |
| `WPMU_SCREENREADER` | `on`, `off` or `auto`: screen-reader mode when nothing else says — [[Screen-reader mode]] |
| `WPMU_SINGLE` | set to `1` to run as one process, as `--single` does |
| `WPMU_RESTART_TIMEOUT` | how long `/restart` waits for the new copy, for example `20s` — [[Restarting without dropping connections]] |

There are a few more that wpmu uses internally or that exist for developers (`WPMU_RESTART_STATE`, `WPMU_RESTART_FDS`, `WPMU_RESTART_READY` carry a restart to the new process; `WPMU_UPDATE_API`, `WPMU_UPDATE_WEB` and `WPMU_UPDATE_REPO` point the updater at another server for testing; `WPMU_DUMP_DIR` records console screens). Do not set them in normal use.

## Exit status

0 after a normal `/quit`, `-v` or `-h`; 2 for an unknown option; 1 when wpmu cannot start (for example when it is not run in a terminal).

See also: [[First run]], [[Files and folders]].
