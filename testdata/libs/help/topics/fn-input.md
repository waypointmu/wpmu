---
title: Input line functions
topics: input functions, kbcharback(), kbcharfwd(), kbdel(), kbgoto(), kbhead(), kblen(), kbmatch(), kbpoint(), kbtail(), kbwordleft(), kbwordright(), keycode(), read()
section: Functions
order: 60
---
# Input line functions

These functions read and edit the line you are typing, so a macro bound to a key can move the cursor, delete a word or complete a
name. They are what the editing keys of the TinyFugue library are built from (see [[Key bindings in scripts]]).

Positions in the input line count from 0 and are measured in bytes: a plain letter is one byte, an accented letter is two or more.
`kbcharback()` and `kbcharfwd()` step over whole characters for you. A position outside the line is moved to its nearest end.

The functions act on the input line as it is at that moment. From a key binding, or a command typed on the line, that is the line
you are editing. From a trigger or a timer it is whatever happens to be half-typed, so keep these functions to key bindings.

The examples below fill the line with `/input` first. See [[/input and /grab|/input]] and
[[/dokey]].

## kblen()

`kblen()` returns the length of the input line in bytes.

## kbpoint()

`kbpoint()` returns the position of the cursor.

## kbgoto()

`kbgoto(position)` moves the cursor and returns where it ended up, which differs from `position` when that was outside the line.
Call it with `/test` when you do not need the result.

## kbhead() and kbtail()

`kbhead()` returns the text before the cursor and `kbtail()` the text from the cursor to the end.

```
/input look at the dragon
/echo len=$[kblen()] point=$[kbpoint()]
/test kbgoto(8)
/echo [$[kbhead()]] [$[kbtail()]] point=$[kbpoint()]
/echo $[kbgoto(-3)] $[kbgoto(99)]
```

Output:

```
len=18 point=18
[look at ] [the dragon] point=8
0 18
```

## kbdel()

`kbdel(position)` deletes the text between the cursor and `position`, in either direction, and returns the new cursor position. A
position outside the line deletes nothing and rings the bell.

```
/input look at the dragon
/test kbdel(kbwordleft())
/echo [$[kbhead()]] cursor $[kbpoint()]
```

Output:

```
[look at the ] cursor 12
```

That pair is how a "delete the word before the cursor" key works.

## kbwordleft() and kbwordright()

`kbwordleft()` returns the position of the start of the word before the cursor; `kbwordright()` the position just past the end of
the word after it. Each takes an optional position to start from instead of the cursor. A word is a run of letters and digits plus
the characters in the `wordpunct` variable (see [[Special variables]]).

```
/input one two  three
/test kbgoto(6)
/echo $[kbwordleft()] $[kbwordright()] $[kbwordleft(0)]
```

Output:

```
4 7 0
```

To move by words from keys:

```
/def -b'^[b' = /test kbgoto(kbwordleft())
/def -b'^[f' = /test kbgoto(kbwordright())
```

## kbmatch()

`kbmatch()` finds a bracket's partner. Starting at the cursor, or at the position you give, it looks right for one of `( ) [ ] { }`
and returns the position of the bracket that matches it, or -1 if there is none.

```
/input say (hi there) now
/echo $[kbmatch(0)] $[kbmatch(13)] $[kbmatch(14)]
```

Output:

```
13 4 -1
```

## kbcharback() and kbcharfwd()

`kbcharback(n)` returns the position `n` characters before the cursor, and `kbcharfwd(n)` the position `n` characters after it,
stepping over accented letters as single characters. They never go past the ends of the line. They only work out a position; pass it
to `kbgoto()` or `kbdel()` to act on it. The argument is required.

```
/input héllo
/echo $[kblen()] $[kbcharback(1)] $[kbcharback(2)]
/test kbgoto(1)
/echo $[kbcharfwd(1)] $[kbcharfwd(9)]
```

Output:

```
6 5 4
3 6
```

`héllo` is 6 bytes because `é` takes two, so two characters back from the end is byte 4, and one character forward from byte 1
skips both bytes of the `é`.

## keycode()

`keycode(name)` returns the characters your terminal sends for a named key, so you can bind it with `/def -b` or `/bind`. Both
clients know the keys of an xterm-compatible terminal: `Up`, `Down`, `Left`, `Right`, `Insert`, `Delete`, `Home`, `End`, `PgUp`,
`PgDn` and `F1` to `F12`. The names are case-sensitive, and an unknown name gives an empty string.

```
/def -i bindkey = /let k=$[keycode({1})]%; \
    /if (k !~ "") /def -b'%{k}' = %{-1}%; /endif
/bindkey F5 /recall
```

After this, F5 runs `/recall`.

## read()

`read()` is an old way of reading a line from the keyboard. In WaypointMU it prints a warning that it is deprecated, and that the
keyboard can only be read from a command line command, and returns an empty string. Use `tfread()` instead: see
[[File and stream functions]].

## Compatibility

TinyFugue-compatible. `keycode()` answers from a fixed table of xterm key names rather than the terminal database, and `read()`
never reads.

## See also

[[Functions]], [[Key bindings in scripts]], [[/bind and /unbind|/bind]], [[/dokey]], [[/input and /grab|/input]]
