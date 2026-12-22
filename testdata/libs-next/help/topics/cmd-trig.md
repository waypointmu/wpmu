---
title: /trig and its shortcuts
topics: /trig, /trigp, /trigc, /trigpc, /act
section: Commands
order: 100
---
# /trig and its shortcuts

Quick ways to make a trigger when all you need is a pattern and something to do. Each is a short form of `/def -t`.

## Usage

```
/trig pattern = body
/trigp priority pattern = body
/trigc chance pattern = body
/trigpc priority chance pattern = body
/act pattern = body
```

| Command | Same as |
|---|---|
| `/trig pattern = body` | `/def -p0 -t'pattern' = body` |
| `/trigp pri pattern = body` | `/def -ppri -t'pattern' = body` |
| `/trigc chance pattern = body` | `/def -p0 -cchance -t'pattern' = body` |
| `/trigpc pri chance pattern = body` | `/def -ppri -cchance -t'pattern' = body` |
| `/act pattern = body` | `/trig pattern = body` (an older name) |

## Examples

```
/trig You are thirsty = drink water
/trigp 5 You are hungry = eat bread
/trigc 30 *sneezes* = :says bless you
/listtrig
```

```
% 751: /def -p0 -mglob -t'You are thirsty' = drink water
% 752: /def -p5 -mglob -t'You are hungry' = eat bread
% 753: /def -p0 -c30 -mglob -t'*sneezes*' = :says bless you
```

When you are hungry, `eat bread` is sent to the game; a sneeze gets a blessing about three times in ten.

## Details

* The pattern is everything before the `=`, with no quotes needed even when it contains spaces. It uses the current `%matching` style
  (normally glob, where `*` matches anything).
* The body is a normal macro body: text that does not start with `/` is sent to the game, and `/commands` run.
* The macros have no name. Remove one with `/untrig pattern`, or by number with `/undefn`.
* Priority defaults to 0, one lower than a `/def` trigger's default of 1, so a `/def` trigger on the same line wins.
* `/trigpc` and `/trigp` need a number for the priority (and `/trigpc` and `/trigc` for the chance); anything else prints
  `% TRIGPC: invalid or missing numeric argument`.
* All of them return the new macro's number, or 0.

## Compatibility

TinyFugue-compatible. `/trigpc` is a builtin and WaypointMU runs `/act` natively; `/trig`, `/trigp` and `/trigc` come from the standard
library, so they need it loaded (it is, normally).

## See also

[[/def]], [[Triggers]], [[/undef and related]], [[/listdef and the other lists]], [[Priority and fall-through]]
