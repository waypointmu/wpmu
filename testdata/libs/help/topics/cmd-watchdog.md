---
title: /watchdog and /watchname
topics: /watchdog, /watchname
section: Commands
order: 100
---
# /watchdog and /watchname

Two spam filters for busy games: `/watchdog` hides a line that repeats too often, and `/watchname` hides a player who talks too much.

## Usage

```
/watchdog [on|off]
/watchdog count lines
/watchname [on|off]
/watchname count lines
```

## Examples

```
/watchdog
% watchdog disabled.
/watchdog on
% watchdog enabled, searching for 2 out of 5 lines
/watchname 3 10
% watchname enabled, searching for 3 out of 10 lines
/watchname off
% watchname disabled.
```

## Details

* With no argument, each command says whether its filter is on. `on` and `off` switch it (the same as setting `%watchdog` or `%watchname`). Two numbers switch it on with new limits; both numbers are needed.
* `/watchdog count lines`: a line from the game is hidden when exactly the same text appeared `count` times among the `lines` lines before it. The default is 2 out of 5.
* `/watchname count lines`: when the first word of a line (usually a name) also started enough of the last `lines` lines to make `count` in all, WaypointMU says `% Watchname: gagging "{Name}*"` and defines a gag for lines starting with that word, so they stay hidden from then on. Lines starting with a space are never counted. The default is 4 out of 5. Remove the gag with `/nogag` or `/purge` when you want to hear from them again.
* Both filters only act while `%gag` is on.
* The limits are kept until you change them; they are not saved between runs, so put the commands in your startup file.
* Both clients check every line from the game after its triggers ran, as TinyFugue does: a line a trigger already gagged is not
  counted again, and a hidden line stays out of the window, but triggers still saw it.

## Compatibility

TinyFugue-compatible.

For runaway Lua or JavaScript code (a different kind of watchdog), see `%script_deadline` in [[Security and permissions]].

## See also

[[/gag and /nogag]], [[Triggers]], [[Special variables]]
