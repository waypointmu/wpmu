---
title: /listdef and the other lists
topics: /listdef, /listtrig, /listhook, /listgag, /listhilite, /listpartial, /listfullhilite, /listbind
section: Commands
order: 100
---
# /listdef and the other lists

Ready-made forms of `/list` that show one kind of macro: triggers, gags, hilites, key bindings or hooks. Each takes an optional glob
pattern to narrow the list.

## Usage

```
/listdef [list options] [name]
/listtrig [pattern]
/listgag [pattern]
/listhilite [pattern]
/listfullhilite [pattern]
/listpartial [pattern]
/listbind [keys]
/listhook [event]
```

| Command | Lists | The pattern matches |
|---|---|---|
| `/listdef` | anything `/list` would; it takes the same options | the name |
| `/listtrig` | triggers with no display attributes | the trigger's pattern |
| `/listgag` | gags | the trigger's pattern |
| `/listfullhilite` | triggers that colour or highlight the whole line | the trigger's pattern |
| `/listpartial` | triggers with partial (`-P`) attributes | the trigger's pattern |
| `/listhilite` | both of the above | the trigger's pattern |
| `/listbind` | key bindings | the key sequence |
| `/listhook` | hooks | the event and its pattern |

With no pattern, each lists every macro of its kind. Invisible macros (such as the library's own) are left out. As in TinyFugue, `/listhilite` and `/listfullhilite` select by look, so they
do not show the triggers `/hilite` made, which keep the attribute `h` itself; `/list -msimple -t'pattern'` shows those
([[/hilite and /nohilite]]).

## Examples

```
/def -t'You are hungry' hungry = eat bread
/gag *spam*
/def -aBCred -t'*attacks you*' danger
/bind ^[z = /echo z
/hook LOGIN = /echo in
/listtrig
/listgag
/listfullhilite
/listbind
/listhook
```

```
% 751: /def -p1 -mglob -t'You are hungry' hungry = eat bread
% 752: /def -p0 -ag -mglob -t'*spam*'
% 753: /def -p1 -aBCred -mglob -t'*attacks you*' danger
% 754: /def -b'^[z' = /echo z
% 755: /def -p0 -hLOGIN = /echo in
```

## Details

* The patterns are always glob patterns, whatever `%matching` says. `[` starts a character class in a glob, so a key sequence such as
  `^[z` cannot be given literally; `/listbind ^?z` matches it.
* `/listpartial`, and so the second half of `/listhilite`, prints `% LIST -P: "-P" requires "-mregexp -t<pattern>"` instead of a list.
  TinyFugue's own library does the same. `/list -s -t` lists every trigger and marks partial hilites `(partial)`.
* All of them return what `/list` returns: the number of the last macro listed, or 0.

## Compatibility

TinyFugue-compatible. They come from the standard library; WaypointMU runs them natively.

## See also

[[/list]], [[/purge and related]], [[/save and related]], [[/def]]
