---
title: /reply and /retry
topics: /reply, /retry, /retry_off
section: Commands
order: 100
---
# /reply and /retry

`/retry` keeps trying to connect to a world that is down until it answers. `/reply` is an old name for switching trigger commands on and off.

## Usage

```
/retry world [delay]
/retry_off [world]
/reply [on|off]
```

## Examples

The game is rebooting; connect as soon as it is back, trying every 30 seconds:

```
/retry mymud 30
```

Give up waiting:

```
/retry_off mymud
```

## Details

* `/retry world` connects to `world` now. If the connection fails, it tries again after `delay` seconds (60 when you give none), and again after each failure, until a connection succeeds. Then it stops by itself.
* It works with two hooks, a `CONFAIL` hook that schedules the next attempt with `/repeat` and a `CONNECT` hook that removes both when you get in. They are named `~retry_fail_world` and `~retry_succ_world`, so `/list ~retry*` shows them.
* `/retry_off world` cancels the retry for one world; `/retry_off` alone cancels them all. An attempt already scheduled by `/repeat` still runs once; kill it with `/kill` (see `/ps`) if that matters.
* `/reply on` and `/reply off` are the same as `/set borg on` and `/set borg off`: whether the commands in your triggers' bodies run when they match (their highlights and gags still apply). The name is kept so old scripts still load.
* All three are library commands.

## Compatibility

TinyFugue-compatible.

## See also

[[/connect]], [[/reconnect]], [[Hooks]], [[/repeat]], [[Special variables]]
