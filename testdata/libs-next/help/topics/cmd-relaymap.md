---
title: /relaymap
topics: /relaymap, relay maps
section: Commands
order: 100
only: tui
---
# /relaymap

Tell a relay where to look things up: who may sign in, which worlds exist, what to record. A map is one source of answers, such as a web address. This page is for the person who runs a public relay ([[Control on a public relay]]).

## Usage

```
/relaymap [options] role kind:method address [options]
/relaymap -l
/relaymap -t role key
/relaymap -c
```

The first form declares a map for a role. `kind` is the kind of source: `rest` (a web service, over `https`), `json` (a file; read only), or `postgres` or `sqlite` (a database, read only, with a `SELECT` in a variable named by `-s`; only in builds that include them). For `rest`, `method` is `GET`, `POST`, `PUT` or `PATCH`, and `address` is where to ask.

## Options

| Option | Meaning |
|---|---|
| `-k VAR` | the name of a variable that holds a secret, such as an API key; its value is used where the declaration writes `%{VAR}`, for instance in a header |
| `-s VAR` | the name of a variable that holds a database query |
| `-c SECONDS` | how long an answer is kept before asking again (60 by default) |
| `-w` | the relay sends to this map instead of looking things up in it (a `rest` map with no method then uses `POST`) |
| `-H 'Name: value'` | add a header (repeat for more) |
| `-r 'template'` | the shape of the answer, with `%{field}` where each value sits |
| `-b 'body'` | the body to send |
| `-x 'field=$[expr]'` | a field worked out from the others, by an expression of the language |
| `-l` | list the declared maps |
| `-t role key` | ask the map once, without using what is kept, and print each step: the answer, the values found, the fields worked out, and the result |
| `-c` (alone) | remove every declared map |

## The roles

The relay looks things up in `accounts`, `policy`, `worlds`, `groups`, `limits`, `moderation` and `commands`, and sends to `results`, `heartbeat`, `history`, `audit`, `notices` and `events`: declare those with `-w`, and the others without. A `rest` map the relay sends to needs `-b`, the body to send (the `history` map needs none). Each role has its own fields; `accounts`, for one, has `sub` (who), `may_connect`, `reason`, `enabled`, `expires`, `group`, `max_sessions`, `per_device` and the like. `-t` shows which fields a map filled.

## Details

* `-k` and `-s` read the variable's value when you declare the map. The declaration shows no secret: `-l` never prints a value.
* A map that is slow or down is never waited for by the relay: it uses what it kept, and a failed refresh keeps the last good answer.
* Addresses that are not on the web (a private network, or plain `http`) are refused unless listed in `relay_map_allow`.
* A role has one map: declaring it again replaces it. The older `users` source may have several, searched in order.
* **After `/restart`** the declarations come back: they are carried as you typed them, and the new wpmu declares each again, reading the `-k` and `-s` variables from the restored variables. The secret itself is not copied anywhere new; the variable already held it. What the maps had kept, and any answer they fetched, is not carried: the maps start empty and fill again with the first lookups. An older wpmu that does not know this carries nothing, and you declare them again.
* `/relaymap -c` forgets the declarations, so a later `/restart` carries none.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[Control on a public relay]], [[Relay history on a public relay]], [[Restarting without dropping connections]], [[/relay]]
