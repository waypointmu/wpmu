---
title: /repeat
topics: /repeat
section: Commands
order: 100
---
# /repeat

Run a command again and again, on a timer: a background process that keeps going while you play.

## Usage

```
/repeat [-w[world]] [-n] [-S] [-P] [-time] count command
```

`count` is how many times to run `command`, or `i` for "forever" (until you `/kill` it).

## Options

| Option | Meaning |
|---|---|
| `-time` | Wait this long between runs. Seconds (`-30`, `-0.5`), or `h:m` / `h:m:s` (`-0:5` is five minutes). Without it, the delay is `%ptime` (1 second unless you changed it). |
| `-n` | Run the first time at once instead of waiting one delay first. |
| `-S` | Synchronous: run all `count` times right now, one after another, and return the last result. No process is created. |
| `-P` | Run once each time a prompt arrives (from the `-w` world, if given), instead of on a timer. Ordinary lines do not count. With `%lpquote` on, every `/repeat` and `/quote` works this way. |
| `-w[world]` | Accepted for compatibility with TinyFugue scripts. The command still runs in whichever world is current when it runs; to aim at one world, put the world in the command (`/send -wworld text`). |

## Examples

Say hello three times, now:

```
/repeat -S 2 /echo hello
hello
hello
```

Check your score every five minutes, forever:

```
/repeat -0:5 i score
```

Drink a potion every 90 seconds, ten times, starting now:

```
/repeat -n -90 10 drink potion
```

## Details

* Without `-S`, `/repeat` returns the new process's number (its PID) at once, and the command runs later. `/ps` lists the processes and `/kill` stops one.
* `command` is a line run as if typed in a macro body: it can be a `/command` or text sent to the world. It is expanded each time it runs, so `$[time()]` or `%{var}` give a fresh value each time.
* A process remembers the script that started it and runs with that script's permissions (see [[/restrict]]).
* `-S i` is refused: it would never finish. A count of 0 or less, a count followed by other characters (`3x`), or a missing command are errors, and `/repeat` returns 0.
* After the last run the process ends by itself.

## Compatibility

TinyFugue-compatible, except that `-w` does not make the named world current while the command runs.

## See also

[[/ps]], [[/kill]], [[/quote]], [[Timers and processes]], [[Running commands at a time]], [[Tick timers]]
