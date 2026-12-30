---
title: /ondone
topics: /ondone
section: Commands
order: 100
---
# /ondone

Run something once when a process ends, a connection attempt finishes or a stream closes.

## Usage

```
/ondone -p<pid>|-c<world>|-h<handle> = body
```

## Details

* `-p` waits for a process, as numbered by [[/ps]].
* `-c` waits for the connection attempt to a world; with no name, the current world.
* `-h` waits for a stream opened with `tfopen()` to close.

The body never runs at once, even when the thing has already ended: it runs at the next turn of the scheduler, with the permissions of whoever registered it.

## Examples

```
/ondone -cCave = /echo the attempt to reach Cave is over
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/connect]], [[/ps]], [[/await]]
