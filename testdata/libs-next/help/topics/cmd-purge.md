---
title: /purge and related
topics: /purge, /purgedef, /purgedeft, /purgetrig, /purgehook, /purgegag, /purgehilite, /purgebind
section: Commands
order: 100
---
# /purge and related

Removes every macro that matches a description: all your triggers on a pattern, every gag, every macro whose name starts with `ant_`.
`/purge` takes the same selection options as `/list`, so the safe habit is to `/list` first and then `/purge` with the same words.

## Usage

```
/purge [selection options] [name] [= body]
/purgedef [name]
/purgedeft [name]
/purgetrig [pattern]
/purgegag [pattern]
/purgehilite [pattern]
/purgebind [keys]
/purgehook [event]
```

| Command | Removes |
|---|---|
| `/purge ...` | every visible macro matching the options, as `/list` selects them |
| `/purgedef [name]` | macros with a name that are not hooks or key bindings (all of them when no name is given) |
| `/purgedeft [name]` | named triggers |
| `/purgetrig [pattern]` | triggers with no display attributes whose pattern matches |
| `/purgegag [pattern]` | gags whose pattern matches |
| `/purgehilite [pattern]` | triggers with colours or hilites whose pattern matches |
| `/purgebind [keys]` | key bindings whose key sequence matches |
| `/purgehook [event]` | hooks whose event matches |

The options of `/purge` are those of [[/list]]: `-t`, `-h`, `-b`, `-a`, `-m`, `-i`, `-I` and the rest.

## Examples

```
/def ant_a = /echo a
/def ant_b = /echo b
/def bee = /echo bee
/list -s ant_*
/purge ant_*
/list -s
```

```
% 751: ant_a
% 752: ant_b
% 753: bee
```

Remove triggers and gags by pattern:

```
/def -t'Bob says*' bob1 = /echo b1
/gag *Bob shouts*
/purgetrig Bob*
/purgegag *Bob*
```

Both are gone afterwards. The pattern you give is a glob that is matched against each trigger's own pattern, so `Bob*` matches the
trigger pattern `Bob says*`.

## Details

* `/purge` with nothing after it removes **every** visible macro you have defined. The library's macros survive because they are
  invisible, but yours do not. Always give a name or an option.
* The name is one pattern: `/purge {ant_a|bee}` removes those two, `/purge g*` everything whose name starts with `g`.
* Invisible macros are left alone unless you give `-i` (also these) or `-I` (only these).
* `/purge` returns the number of macros it removed.
* The shortcut commands always use glob patterns. `[` starts a character class in a glob, so for key sequences such as `^[z` write
  `/purgebind ^?z`.

## Compatibility

TinyFugue-compatible. The shortcut commands come from the standard library; WaypointMU runs them natively.

## See also

[[/list]], [[/listdef and the other lists]], [[/undef and related]], [[/def]]
