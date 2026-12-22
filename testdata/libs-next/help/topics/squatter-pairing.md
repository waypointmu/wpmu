---
title: Pairing devices
topics: squatter-pairing, pair, pairing, relay-pairing
section: Remote access
order: 40
only: tui
---
# Pairing devices

`/relay pair [viewer|operator|admin]` prints a one-time pairing code (default role: `squatter_pair_role`, admin), when it expires, the TLS fingerprint and the address to connect to. The code works once. Nothing it prints goes into history, the log or any session's scrollback. Only you can run it by typing: a macro, a trigger or a remote device cannot make a code (your own startup files and `-c` can, which is how a headless wpmu is paired). From another shell on the same machine, `wpmu --pair [role]` makes a code for the running relay.

## Roles

| role | can |
|---|---|
| viewer | read output and scrollback only |
| operator | also type into games |
| admin | also run commands in this client (`/` commands, scripts), edit worlds, and change relay settings |

An admin can do whatever a command typed here can do, including `/sh` and `/load` unless restricted (`squatter_restrict`). Pair only your own devices as admin, and give other people viewer or operator. See [[Relay security]].

## The fingerprint

The first time a display connects it shows the certificate's fingerprint and remembers it (the WaypointMU Client asks you to choose Trust and pair; wpmu's `/attach` asks too). Compare it with `/relay fingerprint` or the line `/relay pair` prints. A different fingerprint later means a different certificate: do not accept it unless you changed it yourself.

## Managing devices

| command | does |
|---|---|
| `/relay list` | connected clients, paired devices, sessions |
| `/relay who` | who is attached, which world, who is typing |
| `/relay kick <name or id>` | disconnect a client (it may reconnect) |
| `/relay unpair <name or id>` | forget a device for good and disconnect it |

The name is the whole rest of the line (device names have spaces); an id prefix needs 4 or more characters.

Five failed pairing attempts from one address in five minutes lock that address out for five minutes.
