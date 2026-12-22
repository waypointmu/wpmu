---
title: /time and /runtime
topics: /time, /runtime, /ptime
section: Commands
order: 100
---
# /time and /runtime

`/time` shows the clock; `/runtime` measures how long a command takes. `/ptime` sets the pace of background processes.

## Usage

```
/time [format]
/runtime command
/ptime delay
```

## Examples

```
/time
01:31
/time %%Y-%%m-%%d %%H:%%M:%%S
2026-12-03 01:31:06
```

In a macro body or a file you `/load`, as here, write each `%` of the format as `%%`; typed at the prompt, a single `%` is enough.

How long does a loop take?

```
/runtime /repeat -S 1000 /test 1
real=0.000641 cpu=0.000646000000074309
```

Slow down `/repeat` and `/quote` processes that give no delay of their own:

```
/ptime 2
```

## Details

* `/time` prints the current time using `format`, or `%time_format` when there is none (`%H:%M` unless you change it). The format codes are those of `ftime()`, listed in [[Time functions]]. `/time` returns the current time as a number of seconds, like `time()`.
* `/runtime` runs `command`, then prints the real (wall clock) time and the processor time it took, in seconds. It returns the command's own result, so `/runtime` can wrap any command in a macro without changing what it returns.
* `/ptime delay` is `/set ptime delay`: the default wait between the runs of `/repeat` and the lines of `/quote`. The delay is in seconds (`0.5`) or `h:m:s`. It starts at 1 second.
* All three are library commands.

## Compatibility

TinyFugue-compatible.

## See also

[[Time functions]], [[/repeat]], [[/quote]], [[Special variables]]
