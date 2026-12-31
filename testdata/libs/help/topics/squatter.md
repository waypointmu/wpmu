---
title: Remote relay
topics: relay, /relay, squatter, /squatter, remote relay, waypoint relay
section: Remote access
order: 10
only: tui
---
# Remote relay

A relay keeps your game connections up and lets other displays attach to them: another wpmu, or the WaypointMU Client (which calls it a "Waypoint Relay"). The games never see you leave when a display closes. The attached display shows the scrollback and lets you type, and wpmu keeps running your triggers. This is the single-user relay: it serves your own devices.

The relay used to be called the squatter. The command is now `/relay`, but its settings are still named `squatter_*` and the topic names `squatter` and `/squatter` still find this page. In wpmu versions before 0.4.0 the commands were `/squatter` and `/pair` (`/squatter on`, `/pair`); now they are `/relay on` and `/relay pair`.

## Quick start

```
/relay on             start it; it says which address it listens on
/relay pair           print a one-time pairing code
/relay pair viewer 30m  the same, with a role and a time
```

Then pair from the other display with this machine's address, port 10328 and the code, and check that the fingerprint it shows is the one wpmu printed. The same steps, in detail: [[Relay quick start]].

## More

* [[Relay address and port]]: change where it listens
* [[Pairing devices]]: codes, roles, the fingerprint, removing devices
* [[What remote clients see]]: what is forwarded and what stays on this screen
* [[Who types]]: you, the remote, or both
* [[Relay settings]]: every `squatter_*` variable
* [[Relay security]]: what is exposed and how to reduce it
* [[Relay hooks]]: react to devices pairing and connecting
* [[Relay troubleshooting]]: when it does not work
* [[Running in tmux or screen]]: leave wpmu running in a multiplexer and attach when you want
* [[Attaching to a headless wpmu]]: `wpmu --headless`, `/attach` and `/connect -r`

## Commands

```
/relay [status | on | off | list | who | fingerprint
        | kick <name> | unpair <name> | port <n> | bind <addr>
        | name <name> | pair [role]]
```

`/relay` alone shows the state, the address and the fingerprint. `on` and `off` set `squatter`. `/relay pair` is the only way to make a code at a terminal; `wpmu --pair` makes one from another shell.
