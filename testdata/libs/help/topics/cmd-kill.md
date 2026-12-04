---
title: /kill
topics: /kill
section: Commands
order: 100
---
# /kill

Stop background processes started by `/repeat` or `/quote`.

## Usage

```
/kill pid ...
```

`pid` is a process number, as `/repeat` returns and `/ps` lists. Give as many as you like.

## Examples

```
/repeat -60 i score
/ps
% 1 r 59.99 score
/kill 1
```

Remember a process number so a macro can stop it later:

```
/def autoscore = /set score_pid=$(/repeat -60 i score)
/def noscore = /kill %{score_pid}
```

## Details

* Each process is stopped and removed at once; a process that is running its command at that moment finishes that run.
* A number with no process prints a warning (`no process 99`) and the others are still stopped.
* A word that is not a number stops `/kill` with "invalid or missing numeric argument".
* `/kill` returns 1 when every process was found, 0 otherwise.

## Compatibility

TinyFugue-compatible.

## See also

[[/ps]], [[/repeat]], [[/quote]], [[Timers and processes]]
