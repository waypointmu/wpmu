---
title: /list
topics: /list
section: Commands
order: 100
---
# /list

Shows your macros: all of them, or the ones that match a description. It is how you check what `/def`, `/gag`, `/hilite` or `/bind`
really created, and how you find a macro's number.

## Usage

```
/list [-s] [-S] [-u] [selection options] [name] [= body]
```

## Options

| Option | Meaning |
|---|---|
| `-s` | short form: one line per macro, with its kind, pattern and name |
| `-S` | sort by name instead of by number |
| `-u` | with `-s`: add how many times each macro has been used |
| `-mstyle` | the pattern style for the name, body and other patterns below (default glob) |
| `-t'pattern'` | only triggers whose pattern matches; `-t` alone: any trigger |
| `-h'EVENT [pattern]'` | only hooks on that event; `-h` alone: any hook; `-h0`: macros that are not hooks |
| `-b'keys'` | only key bindings matching; `-b` alone: any binding; `-b{}`: macros with no binding |
| `-E'pattern'` | only macros whose `-E` condition matches |
| `-T'pattern'` | only macros with a `-T` world type that matches |
| `-wworld` | only macros for that world |
| `-aattrs` | only macros with any of these display attributes (`-ag` gags) |
| `-pN`, `-cN`, `-nN`, `-F` | only macros with that priority, chance, shot count or fall-through flag |
| `-i` | include invisible macros (normally left out) |
| `-I` | only invisible macros |

`name` is a pattern for the macro's name, or `#number` for one macro by number. `= body` is a pattern for the body.

## Examples

```
/def -t'You are hungry' hungry = eat bread
/def greet = /echo Hello, %1!
/def -t'*smiles*' -p4 -c25 -n3 -F joke = :grins
/hook CONNECT = /echo ready
/list
```

```
% 751: /def -p1 -mglob -t'You are hungry' hungry = eat bread
% 752: /def greet = /echo Hello, %1!
% 753: /def -Fp4 -c25 -n3 -mglob -t'*smiles*' joke = :grins
% 754: /def -p0 -hCONNECT = /echo ready
```

The short form, and some selections:

```
/list -s
/list -s -h
/list = /echo*
```

```
% 751: (trig) 'You are hungry' hungry
% 752: greet
% 753: (trig) '*smiles*' joke
% 754: (hook) CONNECT
% 754: (hook) CONNECT
% 752: /def greet = /echo Hello, %1!
% 754: /def -p0 -hCONNECT = /echo ready
```

Usage counts, after `/greet` has been called twice:

```
/list -s -u greet
```

```
% 752: greet (2)
```

## Details

* The full form is a `/def` command that would recreate the macro, so you can copy it into a script file. `/save` writes the same form
  to a file.
* The short form shows the kind in brackets: `(trig)`, `(hook)`, `(bind)`, `(gag)`, `(hilite)`, `(partial)` or a colour such as
  `(bold)`, then the pattern and the name.
* Option values are attached to the letter: `-mregexp`, not `-m regexp`.
* The name is one pattern: `/list g*` lists every macro whose name starts with `g`, and `/list {greet|joke}` lists those two.
* The return value is the number of the last macro listed, or 0 if none matched. `$[ismacro("name")]` uses this to test whether a
  macro exists.
* Macro numbers depend on everything loaded before (the library alone defines several hundred macros), so do not write them into
  scripts.
* Listing goes to the screen. To capture it in a script, use `$(/list ...)`.

## Compatibility

TinyFugue-compatible.

## See also

[[/listdef and the other lists]], [[/def]], [[/purge and related]], [[/save and related]], [[/ismacro and /isvar]], [[Macros]]
