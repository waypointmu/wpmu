---
title: /log
topics: /log, /logme
section: Commands
order: 100
---
# /log

Writes text to a file as it arrives, to keep a record of a session.

## Usage

```
/log [-lgi] [-wworld] [file]
/log [-lgi] [-wworld] on
/log [-lgi] [-wworld] off
/log
```

## Options

| Option | Meaning |
|---|---|
| `-g` | everything: all worlds and the client's own messages (the default) |
| `-wworld` | only that world's output; plain `-w` is the current world |
| `-l` | only the client's own messages |
| `-i` | only what you type |

## Examples

```
/log session.txt              everything
/log -wCave cave.txt          one world
/log -i typed.txt             your commands
/log                          what is being logged
/log -i off                   stop logging input
/log off                      close every log
```

```
% Logging to file session.txt
% Logging global output to session.txt
```

## Details

* Text is added to the end of the file; an existing log is never overwritten. A relative name is relative to the current folder (see [[/lcd, /cd and /pwd]]). `~` stands for your home folder.
* `/log on` (or `/log` with an option and no file) uses the file the `LOGFILE` macro names, `tiny.log` unless you redefine it: `/def LOGFILE=~/mud.log`.
* Each history can have one log; starting another for the same history closes the first. Different histories can log to different files at once, and `nlog()` counts the open logs.
* `/log` alone lists the open logs, or says `Logging disabled.`
* `/log off` with an option closes that log only; without one it closes all of them.
* Every line starts with `%log_prefix`, by default the time and a `#`: `21:04:13 # Kite waves.` In the prefix, `%t` is the time in the `%log_time_format` format. Set `log_prefix` to empty for plain lines.
* With `%ansi_log` on, colours and attributes are written as ANSI codes; with `%wraplog` on, long lines are wrapped as on screen.
* Lines with the `L` attribute are not logged, and neither are lines added with [[/recordline]]. Logging starts now; for text already received use [[/recall]].
* The `LOG` hook runs when a log starts. The status line's `@log` field shows when logging is on.
* There is no separate `/logme` command: to log what you type, use `/log -i`.
* Returns 1 on success, 0 on failure. With `/restrict file` (or stricter) in effect it is refused ([[/restrict]]).
* A log can hold passwords and private conversations; check it before you share it.

## Compatibility

TinyFugue-compatible.

## See also

[[/recall]], [[History]], [[The status line]], [[Special variables]], [[Hooks]]
