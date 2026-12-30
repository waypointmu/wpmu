---
title: The hint bar
topics: /hints, hints, hint bar, key hints
section: Start here
order: 61
---
# The hint bar

A row just above the status line shows the keys for what you are doing: the Ctrl-X keys after you press Ctrl-X, window mode's keys while you arrange a panel, a panel's own keys while it has the focus, and a short note when something needs you (a panel asking to be shown, a lost connection). It is never part of the game's text and never changes the status line you set up.

By default (`auto`) the bar shows while a panel is open or a mode is on, and stays away otherwise. A few hints teach a feature the first times you meet it (three times at most) and then stop.

## /hints

```
/hints
/hints on | off | auto
/hints on | off category
/hints list
/hints reset [category]
/hints dismiss
/hints show category text [-1 id] [-p priority]
```

`/hints` alone turns the bar off, or back on. `on` always shows the best hint, `off` never, `auto` is the default.
<!-- tui -->
Turning the bar on or off (not `auto`, and not one category) also shows or hides the short keys in widget titles ([[/widget]]).
<!-- end -->
 A category turns one kind of hint on or off: `windows`, `devtools`, `emoji`, `packages`, `session`, `firstuse`, `modes`, `user`, or a script's or game's own (`pkg:name`, `ext:name`); `list` shows them with how many one-time hints you have dismissed, `reset` shows those again, and `dismiss` stops the one-time hint on screen now. `show` puts up a hint of your own from TinyFugue; keys written in braces (`{^X n}`) are drawn as keys.

Scripts use `wpmu.hints.show{id=..., text=..., panel=...}` (Lua) or `wpmu.hints.show({...})` (JavaScript), `wpmu.hints.clear(id)` and `wpmu.hints.on()`. A game's hints show only on its own panels and never while you type in the world.

## Details

* What you choose is kept in `state.json` in your data folder; `/set hints=off` in your startup file overrides it for that session.
* With `/visual off`, or for a screen reader, the bar is not drawn; `/winnav keys` lists the keys instead.
* The WaypointMU Client and the web client have a strip above the input line too, but it shows only notices (a panel asking to be shown, the size while you drag a divider), never keyboard hints: the Ctrl-X keys belong to wpmu.

## Compatibility

Not part of TinyFugue; `/hints` and `%hints` are not used by TinyFugue or its library.

## See also

[[Moving between panels]], [[/winnav]]
