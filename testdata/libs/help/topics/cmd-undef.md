---
title: /undef and related
topics: /undef, /undefn, /undeft, /unhook, /untrig
section: Commands
order: 100
---
# /undef and related

Removes macros: by name (`/undef`), by number (`/undefn`), by trigger pattern (`/untrig`, `/undeft`) or by hook event (`/unhook`).

## Usage

```
/undef name [name ...]
/undefn number [number ...]
/untrig [-aattrs] pattern
/undeft pattern
/unhook event [pattern]
```

## Options

| Option | Meaning |
|---|---|
| `-aattrs` | `/untrig` only: remove triggers that have any of these display attributes (`-ag` for gags, `-ah` for hilites) |

## Examples

Remove macros by name. A name that does not exist is reported, and the others are still removed:

```
/def hello = /echo hi
/def bye = /echo bye
/undef hello bye nosuch
```

```
% UNDEF: Macro "nosuch" was not defined.
```

A trigger without a name can be removed by its number, which `/def` returns and `/list` shows:

```
/def -t'*smiles at you*' = :smiles back
/list -s -t'*smiles at you*'
```

```
% 753: (trig) '*smiles at you*'
```

Then `/undefn 753` removes it (your number will differ).

Remove a trigger by its pattern, or a hook by its event:

```
/def -t'You feel weak*' weak = /echo eat!
/untrig You feel weak*
/untrig You feel strong*
/hook DISCONNECT = /echo lost
/unhook DISCONNECT
/unhook DISCONNECT
```

```
% No trigger on You feel strong*.
% No hook on DISCONNECT.
```

Remove a gag (a trigger with display attributes) by its pattern:

```
/gag *advert*
/undeft *advert*
```

## Details

* `/undef` returns how many macros it removed. Names are case-insensitive.
* `/undefn` takes the numbers `/def` returns and `/list` shows; an unknown number prints `% UNDEFN: no macro with number N`.
* `/untrig` and `/undeft` compare the pattern you give with each trigger's pattern **as text**: `*` in your argument matches only a `*`
  in the trigger, not "anything". Use `/purge` when you want wildcards.
* Plain `/untrig pattern` removes triggers with no display attributes. `/untrig -ag pattern` removes gags with that pattern, and
  `/undeft pattern` removes triggers that have any display attribute (gags, hilites, colours). As in TinyFugue, a trigger made by
  `/hilite` keeps the attribute `h` itself, which these selections do not match: remove it with `/purge -msimple -t'pattern'`
  ([[/hilite and /nohilite]]).
* `/unhook` compares the event text, including any pattern after it, the same way.
* When nothing matches, `/untrig`, `/undeft` and `/unhook` print `% No trigger on ...` or `% No hook on ...`.
* Invisible macros (defined with `-i`) are removed too.
* `/nogag pattern` and `/nohilite pattern` are friendlier ways to remove gags and hilites; see [[/gag and /nogag]] and
  [[/hilite and /nohilite]].

## Compatibility

TinyFugue-compatible. `/untrig`, `/undeft` and `/unhook` come from the standard library; WaypointMU runs them natively, so they work even
before the library is loaded.

## See also

[[/def]], [[/purge and related]], [[/list]], [[/hook]], [[Macros]]
