---
title: Time functions
topics: time functions, ftime, ftime(), mktime(), time(), cputime(), idle(), sidle()
section: Functions
order: 30
---
# Time functions

These functions read the clock, turn a time into text, build a time from a date, and tell you how long you or a world have been
quiet.

The language keeps two kinds of time value:

* An **absolute time** is a moment: seconds since 1970-01-01 00:00 UTC, with a fraction down to microseconds. `time()` and
  `mktime()` return one.
* A **duration** is a length of time. Subtracting two absolute times gives one, and so do `idle()` and `sidle()`. A duration prints
  in hours and minutes (`0:30`, or `0:30:05.25` when there are seconds), but in arithmetic and comparisons it is a number of
  seconds, so `idle() > 300` means "more than five minutes". `trunc()` turns one into whole seconds.

Dates are read and written in your local time zone (the `TZ` environment variable). The examples below were run with `TZ=UTC`.

## time()

`time()` returns the current absolute time.

```
/test start := time()
/echo $[time() > 1700000000] elapsed: $[trunc(time() - start)]
```

Output:

```
1 elapsed: 0
```

## ftime()

`ftime(format, time)` returns `time` written out with `format`. `ftime(format)` formats the current time. Format codes start with
`%`:

| code | gives | code | gives |
|---|---|---|---|
| `%Y` | year, `2024` | `%H` | hour, 00 to 23 |
| `%m` | month, 01 to 12 | `%M` | minute |
| `%d` | day of the month | `%S` | second |
| `%j` | day of the year | `%p` | AM or PM |
| `%A`, `%a` | weekday, full and short | `%B`, `%b` | month name, full and short |
| `%F` | `%Y-%m-%d` | `%T` | `%H:%M:%S` |
| `%c` | the usual date and time | `%s` | seconds since 1970 |
| `%.` | microseconds, six digits | `%@` | seconds with fraction |
| `%%` | a `%` sign | | |

An empty format means `%c`. With no arguments at all, `ftime()` returns the current time as seconds with a fraction, like `%@`.

```
/echo $[ftime("%Y-%m-%d", 1710504000)]
/echo $[ftime("%A %B %d", 1710504000)], day $[ftime("%j", 1710504000)]
/echo $[ftime("%F %T.%.", 1710504000.25)]
/echo [$[ftime("", 1710504000)]] ($[ftime("100%%", 0)])
```

Output:

```
2024-03-15
Friday March 15, day 075
2024-03-15 12:00:00.250000
[Fri Mar 15 12:00:00 2024] (100%)
```

A time too large to convert prints an error and returns an empty string.

## mktime()

`mktime(year, month, day, hour, minute, second, microsecond)` returns the absolute time of a date in your local time zone. Only the
year is required; a missing month or day is 1 and every other missing field is 0. Fields that are out of range roll over, so
February 30 becomes March 1. A microsecond outside 0 to 999999 gives -1.

```
/echo $[ftime("%Y-%m-%d %H:%M", mktime(2024, 3, 15, 12, 30))]
/echo $[ftime("%d/%m", mktime(2024, 2, 30))]
/test d := mktime(2024, 3, 15, 12, 30) - mktime(2024, 3, 15, 12)
/echo [%d] is $[trunc(d)] seconds
```

Output:

```
2024-03-15 12:30
01/03
[0:30] is 1800 seconds
```

## cputime()

`cputime()` returns a number of seconds, as a real, meant for timing a piece of work: take it before and after, and subtract.

```
/test t0 := cputime()
/echo $[cputime() - t0 >= 0]
```

Output:

```
1
```

In WaypointMU this counter follows the wall clock rather than the processor time the client has used, and it starts again from 0
every 1000 seconds (about 17 minutes). Use it only for differences over short spans. `/runtime` uses it: see
[[/time and /runtime]].

## idle()

`idle()` returns the duration since you last pressed a key; before your first key it counts from when the client started.
`idle(world)` returns the duration since the named world last sent you text. A world that is not open, or has sent nothing yet,
gives `0.0`.

```
/def -i away = /if (idle() > 1800) /send afk%; /endif
/repeat -300 i /away
```

This checks every five minutes and sends `afk` once you have been away from the keyboard for half an hour.

## sidle()

`sidle()` returns the duration since you last sent a line to the current world, and `sidle(world)` the same for a named world. A
world that is not open, or that you have not sent anything to, gives `0.0`.

```
/def -i keepalive = /if (sidle() > 240) /send look%; /endif
/repeat -w -120 i /keepalive
```

This keeps a connection from timing out: every two minutes it sends `look` if you have sent nothing for four minutes.

## Compatibility

`time()`, `ftime()`, `mktime()`, `idle()` and `sidle()` are TinyFugue-compatible. `cputime()` differs as described above.

## See also

[[Functions]], [[/time and /runtime]], [[Timers and processes]], [[World and connection functions]]
