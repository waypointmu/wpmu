---
title: /beep
topics: /beep
section: Commands
order: 100
---
# /beep

Ring the bell to get your attention, or switch beeping on and off.

## Usage

```
/beep [count]
/beep on
/beep off
```

## Examples

Beep when someone pages you:

```
/def -t'* pages: *' pagebeep = /beep 1
```

Silence every beep for a while:

```
/beep off
```

## Details

* `/beep` alone rings three times; `/beep 2` rings twice. A negative count does nothing and returns 0.
* `/beep off` sets `%beep` to `off`: from then on `/beep` and the input line's own beeps (for example when there is nothing more to delete) stay silent. `/beep on` (or `/set beep on`) turns it back on.
* In wpmu the bell is your terminal's bell, so what you hear or see depends on your terminal's settings.
* In the WaypointMU Client the bell is quiet while you are looking at the world that rang; otherwise it shows a desktop notification ("Bell") for that world, and clicking it brings the world forward.

## Compatibility

TinyFugue-compatible.

## See also

[[Display attributes and colours]], [[Special variables]], [[Hooks]]
