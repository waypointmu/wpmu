---
title: Mapping and speedwalking
topics: map, mapping, map.tf, /map, /mark, /path, /revert, /savepath, /unpath, /unmark, /dopath, spedwalk.tf, /speedwalk
section: Library
order: 70
---
# Mapping and speedwalking

Two library files help you move around a game. `map.tf` records the directions you walk so you can see the path, walk it back, or
save it as a command that walks it again. `spedwalk.tf` lets you type several moves as one word, such as `3n2e`. Load them with:

```
/require map.tf
/require spedwalk.tf
```

## Recording a path (map.tf)

```
/mark               start recording here (clears the path)
/path               show the path so far
/unpath             forget the last step
/revert             walk back one step
/map direction      add a step by hand
/savepath name      make a command that walks the path
/dopath steps       walk a list of steps
/unmark             stop recording and clear the path
```

Once you have typed `/mark`, every line you type that is exactly one of `n s e w ne sw nw se u d` is sent as usual and also added to
the path:

```
/mark
% Will start mapping here.
n
e
e
/path
% Path:  n e e
```

`/revert` sends the opposite of the last step (`s` for `n`, `sw` for `ne`, `d` for `u` and so on) and removes it from the path, so
typing it repeatedly takes you back the way you came. For a step it cannot reverse it says so and keeps the step:

```
/map xyzzy
/revert
% Don't know how to revert from "xyzzy".
```

Use `/map` to add a move that is not a plain direction, such as `/map enter` after you typed `enter`. It adds one word (the first
word you give). `/unpath` drops the last step without moving.

`/savepath name` defines a command `/name` that walks the recorded path from the start. For example, after walking from the bank to
the inn:

```
/savepath inn
/inn
```

`/dopath` walks any list of steps. Each word is sent (or run, if it is a slash command); a number followed by a step repeats it:

```
/dopath 3 n e 2 u
```

sends `n` three times, then `e`, then `u` twice. `/unmark` stops recording: `% Mapping disabled.`

## Speedwalking (spedwalk.tf)

```
/speedwalk          turn speedwalking on, or off again
```

With speedwalking on, a line you type made only of the letters `n s e w u d`, each optionally preceded by a count, is expanded into
single moves:

```
/speedwalk
% Speedwalk enabled.
3n2eu
```

sends `n`, `n`, `n`, `e`, `e`, `u`. Typing `/speedwalk` again prints `% Speedwalk disabled.` If you are also recording a path with
`/mark`, each move is added to it.

Be careful: an ordinary word made only of those letters (`sun`, `used`, `news`) is walked rather than sent while speedwalking is
on. The same goes for diagonals: while speedwalking is on, typing `ne` sends `n` and then `e`. Turn speedwalking off to move
diagonally.

## Details

* The path is kept in the variable `path`, so `/echo %path` shows it and you can `/set path=...` yourself.
* Only lines you type (or send with `/send -h`) are recorded; moves sent by triggers and macros are not.
* `/savepath` defines an invisible macro, which `/list -i name` shows. It is forgotten when you quit; copy its definition into your
  startup file to keep it.

## Compatibility

TinyFugue-compatible: they behave as TinyFugue's library files of the same names.

## See also

[[Hooks]], [[/for]], [[TinTin-style commands]], [[The script library]]
