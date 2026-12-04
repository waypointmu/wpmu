---
title: /ps
topics: /ps
section: Commands
order: 100
---
# /ps

List the background processes that `/repeat` and `/quote` started.

## Usage

```
/ps [-s]
```

## Options

| Option | Meaning |
|---|---|
| `-s` | Short: print only the process numbers, one per line. |

## Examples

```
/repeat -10 2 /echo tick
/ps
% 1 r 9.999990292 /echo tick
```

Each line shows the process number, its kind (`r` for `/repeat`, `q` for `/quote`), the seconds until it next runs, and the command it runs. A `/quote` process shows no command.

Stop every process with a short loop:

```
/def killall = /while ({#}) /kill %1%; /shift%; /done
/killall $(/ps -s)
```

## Details

* Processes are listed in order of their number.
* `/ps` returns the number of processes.
* A process waiting for a prompt (`-P`) shows the time it would have had; it runs when the next prompt arrives.

## Compatibility

TinyFugue-compatible in purpose. The line layout differs from TinyFugue's table: a single line per process, as shown above.

## See also

[[/repeat]], [[/quote]], [[/kill]], [[Timers and processes]]
