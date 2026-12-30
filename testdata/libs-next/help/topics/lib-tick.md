---
title: Tick timers
topics: tick.tf, /tick, /tickon, /tickoff, /tickset, /ticksize
section: Library
order: 40
---
# Tick timers

Many games do things on a regular "tick": you heal, spells wear off, the weather changes. `tick.tf` keeps a countdown to the next
tick, warns you 10 seconds before it, and announces it. Load it with:

```
/require tick.tf
```

## Usage

```
/tickon             start (or restart) the countdown now
/tickset            the same as /tickon
/tickoff            stop the countdown
/tick               show the seconds left until the next tick
/ticksize seconds   set the length of a tick (default 75)
```

## Examples

```
/tick
% Tick counter is not running.
/ticksize 60
/tickon
/tick
% 59.99968 seconds until tick
/tickoff
```

The time is shown to a fraction of a second. Ten seconds before the tick you see `% Next tick in 10 seconds.`, and at the tick
`% TICK`; then the next countdown starts on its own.

Start the countdown when the game shows you a tick, so the two stay in step. A trigger does it for you:

```
/def -mglob -t'You feel refreshed*' tick_sync = /tickon
```

## Details

* `/ticksize` changes the variable `ticksize`, which the next `/tickon` uses. The tick must be longer than 10 seconds.
* The warning and the announcement are the macros `tick_warn` and `tick_action`. Redefine them to do something else, for
  example to sound a bell or to send a command:

```
/def tick_action = /echo -aBCyellow -- TICK
```

* The countdown uses two background processes (see [[Timers and processes]]); `/ps` lists them and `/tickoff` kills them.
* The variable `next_tick` holds the time of the next tick (0 when the countdown is not running).

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name.

## See also

[[/repeat]], [[Timers and processes]], [[Running commands at a time]], [[Triggers]], [[The script library]]
