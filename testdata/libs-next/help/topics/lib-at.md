---
title: Running commands at a time
topics: at.tf, /at
section: Library
order: 50
---
# Running commands at a time

`/at` runs a command at a clock time, today or on a date you give, instead of after a delay. It comes from `at.tf`, which the
standard library loads at startup, so it is always available.

## Usage

```
/at [-v] [[yyyy-]mm-dd] hh:mm[:ss[.uuuuuu]] command
```

## Options

| Option | Meaning |
|---|---|
| `-v` | print the date and time the command is scheduled for |

## Examples

```
/at 23:59 /echo Time for bed.
/at -v 23:59:30 /echo Almost midnight.
% /at: 2026-12-03 23:59:30.000000
/at 12-25 07:30 /echo Merry Christmas!
/at 2099-01-02 08:00 :yawns.
```

The command can be anything you could put in a macro body: a slash command, or text to send to the game.

## Details

* The time is `hh:mm` on a 24-hour clock, optionally with seconds and a fraction of a second. The date, if any, comes before it as
  `mm-dd` or `yyyy-mm-dd`; `/` works in place of `-` between month and day (`12/25`).
* Without a date, a time that has already passed today means tomorrow.
* With a month and day but no year, a date that has already passed this year means next year.
* With a full date in the past, `/at` refuses: `% /at: date and time must be in the future.`
* A time it cannot read gives the usage line:

```
/at noon /echo lunch
% Usage: /at [-v] [[yyyy-]mm-dd] hh:mm[:ss[.uuuuuu]] command
```

* `/at` works by starting a `/repeat` that waits until the time comes, so a scheduled command shows in `/ps` and you cancel it with
  `/kill` and its process number. See [[Timers and processes]].
* The time is your computer's local time. Scheduled commands are forgotten when you quit.

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name.

## See also

[[/repeat]], [[/ps]], [[/kill]], [[Time functions]], [[Tick timers]], [[The script library]]
