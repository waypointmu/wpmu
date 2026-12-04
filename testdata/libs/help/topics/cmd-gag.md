---
title: /gag and /nogag
topics: /gag, /nogag
section: Commands
order: 100
---
# /gag and /nogag

`/gag` hides lines from the game that match a pattern: spam, channel noise, repeated combat messages. `/nogag` removes a gag, or turns
gagging off altogether.

## Usage

```
/gag pattern [= body]
/gag
/nogag pattern
/nogag
```

* `/gag pattern` is the same as `/def -p%{gpri} -ag -t'pattern'`: a nameless trigger that gags the line. Give a body after `=` to run
  commands as well.
* `/gag` alone turns gagging on (sets `%gag` to on) and prints `% Gags enabled.`
* `/nogag pattern` removes the gag with exactly that pattern.
* `/nogag` alone turns all gags off (sets `%gag` to off) without removing them, and prints `% Gags disabled.`

## Examples

```
/gag *has connected.
/gag *has disconnected. = /echo (someone left)
/listgag
```

```
% 751: /def -p0 -ag -mglob -t'*has connected.'
% 752: /def -p0 -ag -mglob -t'*has disconnected.' = /echo (someone left)
```

When someone disconnects, the game's line is hidden and you see `(someone left)` instead.

```
/nogag *has connected.
/nogag
/gag
```

```
% Gags disabled.
% Gags enabled.
```

## Details

* The pattern is everything before any `=`, with no quotes needed. It uses the current `%matching` style (normally glob).
* The priority is the value of `%gpri` (0 unless you change it with `/gpri` or `/set gpri`). Because a gag is an ordinary trigger, it
  takes part in priority like any other: a higher-priority trigger on the same line wins and the gag does not apply, unless that
  trigger is fall-through (`-F`). Raise `%gpri` if your gags should beat your other triggers.
* A gagged line is not shown, but it is still kept in the world's history, where `/recall -ag` can show it. `/def -aG` keeps a line
  out of history and `-aL` out of the log.
* `/nogag pattern` compares the pattern as text, so give it exactly as you gave it to `/gag`. When nothing matches it prints
  `% No trigger on pattern.`
* While `%gag` is off, every gag is ignored; `/gag` with no pattern turns them back on.
* `/gag` returns the new macro's number, or 0.

## Compatibility

TinyFugue-compatible. `/nogag` comes from the standard library.

## See also

[[/hilite and /nohilite]], [[/def]], [[Display attributes and colours]], [[/listdef and the other lists]], [[/purge and related]],
[[Setting shortcuts]]
