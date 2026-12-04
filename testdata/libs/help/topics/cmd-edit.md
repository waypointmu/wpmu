---
title: /edit
topics: /edit
section: Commands
order: 100
---
# /edit

Changes an existing macro in place: give only what should change, and everything else stays as it was. The macro keeps its number and
its place among the others.

## Usage

```
/edit [options] name [= body]
/edit [options] #number [= body]
```

## Options

`/edit` takes the options of [[/def]]. Each one you give replaces the macro's old setting; the ones you leave out are kept.

| Option | Meaning |
|---|---|
| `-t'pattern'` | new trigger pattern |
| `-h'EVENT [pattern]'` | make it a hook on this event; `-h0` stops it being a hook |
| `-b'keys'` | new key binding |
| `-ppriority`, `-cpercent`, `-ncount` | new priority, chance or shot count |
| `-E'expression'` | new condition |
| `-aattrs`, `-P...`, `-A...` | new display or match attributes |
| `-wworld`, `-T'type'` | new world or world type; `-w-` makes it global again |
| `-mstyle` | the style of the new patterns (by default, the style the macro already uses) |
| `-F`, `-q`, `-i` | turn on fall-through, quiet or invisible |

## Examples

```
/def -p2 -t'You feel hungry*' food = eat bread
/edit -t'You are hungry*' food
/list food
```

```
% EDIT: Redefined macro food
% 751: /def -p2 -mglob -t'You are hungry*' food = eat bread
```

Change the body, then the priority:

```
/edit food = eat cake
/edit -p5 food
/list food
```

```
% EDIT: Redefined macro food
% EDIT: Redefined macro food
% 751: /def -p5 -mglob -t'You are hungry*' food = eat cake
```

## Details

* The body only changes when you give `= body`.
* `-F`, `-q` and `-i` can be turned on but not off. To clear them, define the macro again with `/def`.
* An unknown name prints `% EDIT: macro name does not exist`; no name at all prints `% EDIT: You must specify a macro.`
* Selecting a macro by the text it triggers on (TinyFugue's `/edit $text`) is not supported; use the name or `#number`.
* `/edit` returns the macro's number, or 0 if it failed.
* The [[Editing tools]] library has `/edmac`, which puts a macro's definition on the input line for you to change by hand.

## Compatibility

TinyFugue-compatible, except that `$text` selection is not supported.

## See also

[[/def]], [[/list]], [[Editing tools]], [[Macros]]
