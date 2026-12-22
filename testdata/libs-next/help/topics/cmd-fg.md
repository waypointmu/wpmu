---
title: /fg and /bg
topics: /fg, /bg
section: Commands
order: 100
---
# /fg and /bg

Choose which connection is in front: the one whose text you see and that your typing goes to.

## Usage

```
/fg [-nqs] [world]
/fg [-qs] -< | -> | -cN
/bg
```

## Options

| Option | Meaning |
|---|---|
| `-n` | put every connection in the background (no world in front) |
| `-<` | the previous connection in the list |
| `->` | the next connection in the list |
| `-cN` | move N places through the list (negative goes back); wraps around |
| `-q` | jump straight to the newest text instead of pausing on what arrived while you were away |
| `-s` | silent: no error message when the world has no connection |

## Examples

```
/fg Cave           bring Cave to the front
/fg ->             next connection
/fg -c-2           two connections back
/bg                no world in front
/echo $[fg_world()]
```

## Details

* The world must have a connection (open, or dead but not yet forgotten). Use [[/world]] to switch or connect, whichever is needed.
* With no world and no option, `/fg` picks the first connection in the list.
* Returns 2 if the world was already in front, 1 if it switched, 0 on failure (`no socket named 'Cave'`).
* After switching, the `WORLD` hook runs. Text that arrived while the world was in the background follows a divider line, as `%textdiv` sets.
* `/bg` is a library macro for `/fg -n`. In wpmu, Ctrl-] runs `/bg` and Esc `{` and Esc `}` go to the previous and next world. In the WaypointMU Client, clicking a tab, Alt-1 to Alt-9 and Ctrl-Tab switch connections. See [[keys]].
* `-l` is accepted and has no effect.

## Compatibility

TinyFugue-compatible.

## See also

[[/world]], [[/listsockets]], [[/dokey]], [[World and connection functions]]
