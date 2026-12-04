---
title: /split
topics: /split
section: Commands
order: 100
---
# /split

Splits text of the form `name = value` (or `name=value`) into its two halves, which are then available as `%P1` and `%P2`. Library
commands use it to read `/command name=value` arguments; your own macros can too.

## Usage

```
/split text
```

## Examples

```
/def setopt = /split %*%; /set %P1=%P2%; /echo set %P1 to %P2
/setopt mood = cheerful today
```

```
set mood to cheerful today
```

The halves, for a few inputs (shown as `[%P1] [%P2]`):

| Input | `%P1` | `%P2` |
|---|---|---|
| `hp = 40` | `hp` | `40` |
| `color=red` | `color` | `red` |
| `justtext` | `justtext` | (empty) |
| `= x` | (empty) | `x` |

## Details

* Blanks around the `=` are dropped. Only the first `=` splits; later ones belong to the value.
* `%P1` and `%P2` stay set after `/split` returns, until the next regexp match changes them.
* `/split` returns 1 when the text could be split, which is almost always. It prints nothing.
* After `/require tintin.tf`, `/split` is replaced by the TinTin-style command of the same name, which does something else (it turns on
  the split screen, `/visual on`). See [[TinTin-style commands]].

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[/first, /last, /nth and /rest]], [[Regular expressions|regexp]], [[Substitution]]
