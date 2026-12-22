---
title: /save and related
topics: /save, /savedef, /savetrig, /savehook, /savegag, /savehilite, /savebind
section: Commands
order: 100
---
# /save and related

Writes macros to a file as `/def` commands, so `/load` can bring them back later. `/save` takes the selection options of `/list`; the
other commands save one kind of macro to a default file.

## Usage

```
/save [-a] file [selection options] [name]
/savedef [file]
/savetrig [file]
/savegag [file]
/savehilite [file]
/savebind [file]
/savehook [file]
```

## Options

| Option | Meaning |
|---|---|
| `-a` | `/save` only: add to the end of the file instead of replacing it |

After the file name, `/save` accepts everything [[/list]] does (`-t`, `-h`, `-b`, `-a`, `-i`, a name pattern...) to choose which macros
are written.

| Command | Saves | Default file |
|---|---|---|
| `/savedef` | named macros that are not hooks or key bindings | `~/tiny.macros` |
| `/savetrig` | triggers with no display attributes | `~/tiny.trig` |
| `/savegag` | gags | `~/tiny.gag` |
| `/savehilite` | hilites, coloured triggers and partial hilites | `~/tiny.hilite` |
| `/savebind` | key bindings | `~/tiny.bind` |
| `/savehook` | hooks | `~/tiny.hook` |

## Examples

```
/def -t'You are hungry' hungry = eat bread
/def greet = /echo Hello, %1!
/save mine.tf greet
/save -a mine.tf -t'You are*'
```

```
% Writing macros to mine.tf
% Appending macros to mine.tf
```

The file now holds:

```
/def greet = /echo Hello, %1!
/def -p1 -mglob -t'You are hungry' hungry = eat bread
```

Save your gags to a file of their own:

```
/gag *spam*
/savegag gags.tf
```

## Details

* Nothing is loaded back automatically. Put `/load mine.tf` (or `/loaddef`, `/loadgag`...) in your startup file. See [[Startup files]].
* The file is written in the form `/list` shows. If you keep many or complicated macros, writing them by hand in your own script files
  is easier to maintain than saving and reloading.
* Invisible macros are skipped unless you give `-i`, so the library's macros are never written out.
* The default file names come from macros named `MACROFILE`, `TRIGFILE`, `GAGFILE`, `HILITEFILE`, `BINDFILE` and `HOOKFILE`. To change
  one, redefine the macro, for example `/def -i MACROFILE = ~/mud/macros.tf`.
* The shortcut commands always replace the file; only `/save -a` appends.
* `/save` with no file name prints `% SAVE: missing filename`. A relative name is relative to the current folder (see [[/lcd]]).
* `/save` returns the number of the last macro written, or 0.
* Writing files is subject to the client's permissions; see [[Security and permissions]].

## Compatibility

TinyFugue-compatible. The shortcut commands come from the standard library.

## See also

[[/load and related]], [[/list]], [[/saveworld]], [[Startup files]], [[Files and streams]]
