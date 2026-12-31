---
title: The /relay command
topics: relay command, relay subcommands
section: Commands
order: 100
only: tui
since: wpmu 0.4.0
---
# The /relay command

Turns wpmu's remote relay on and off, and manages the devices paired with it. The relay keeps your game connections running while you are away, and lets you come back from another terminal or the desktop client. The full story is in [[squatter]].

## Usage

```
/relay [status]            whether it is on, and where it listens
/relay on | off            start or stop it
/relay pair [role] [time]  print a one-time pairing code (time: 90s, 5m, 1h)
/relay list                connected clients and paired devices
/relay who                 who is attached, what each views and
                           types in, and who controls
/relay doctor              what this wpmu holds: is it the relay?
/relay kick name           disconnect a device (name or id prefix)
/relay unpair name         forget a paired device
/relay fingerprint         the TLS fingerprint to check when pairing
/relay port number         the port it listens on
/relay bind address        the address it listens on
/relay name text           the name it shows to clients
/relay passphrase [off]    what your devices pair with from your account
/relay address [host|off]  where your account says the relay is
/relay cert chain key|off  a certificate a browser trusts
```

## Details

* `/relay on` prints the address it listens on. Put `/set squatter=on` in your startup file to start it every time. The settings are still named `squatter_*`.
* `/relay pair` is the only way to make a pairing code. Type it yourself: a trigger, hook or script is refused. The code is shown to you alone and is kept out of history and logs.
* The commands that were `/squatter` and `/pair` in older wpmu versions are now `/relay` and `/relay pair`.

## /relay who

It lists who is attached (name, role, which world each looks at, and where each is typing), the terminal width games are told, and then a **Control:** section: for every shared session, who controls it.

```
Control:
  Cave                 another client
  Hub                  this relay (its triggers and timers run)
```

A session is controlled by "this relay (its triggers and timers run)", "another client", "an admin", or "this terminal (taken with /assume)". The section is left out when nobody is attached or has taken control, since then the relay controls everything. See [[/assume and /release]].

## /relay doctor

A read-only report for an operator who has more than one wpmu running and wants to know whether the one in front of them is the relay. It prints, each line starting with `%`:

* the engine's process number and its data folder;
* whether the relay is on and where it listens, how many sessions it holds, how many this client has, and the relay's holder id;
* one line for each session: its world, address (with `(tls)` for TLS), state, kind and the id the relay knows it by; a further connection of the same world also shows its ordinal;
* `registry ok`, or how many problems there are ([[/registry]] lists them), and anything the world database disagrees about;
* the other wpmu programs running for this user: process number, name and worlds.

If the process number and the sessions here are the ones you expect, this is the relay.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[squatter]], [[/online]], [[squatter-pairing]], [[squatter-settings]], [[/attach]], [[/registry]], [[/assume and /release]]
