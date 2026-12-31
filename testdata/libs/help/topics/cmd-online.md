---
title: The /online command
topics: /online, online, waypoint online, account relays
section: Commands
order: 101
only: tui
---
# The /online command

Signs wpmu in to Waypoint Online. A relay on a signed-in wpmu that has a passphrase is listed in your account, so your other devices find it by name.

## Usage

```
/online [status]           whether you are signed in, and whether
                           this relay is listed
/online login [--code]     sign in on the website
/online copy               copy the sign-in address
/online paste              show the box for the code again
/online logout             sign out; the relay leaves the list
/online disconnect         stop pairing from the account
/online connect            allow it again
/online relays             the relays in your account
/online attach name        be a display of one of them
```

## Signing in

You sign in on the website, never in wpmu. On the computer you sit at, the browser hands the sign-in back by itself. Over SSH, or with `--code`, the page shows one line: paste it into the box. That line signs in as you, so paste it only into the wpmu that gave you the address, and never send it to anyone. A link to the page that somebody else sends you is a way to steal your account.

In screen-reader mode, or for a headless relay, use a shell: `wpmu --online login`.

## Making your relay show up

```
/relay on
/online login
/relay passphrase
/relay address myhost.example.net
```

The passphrase is typed twice into a box and stays on this computer; only a check value is kept. Your account gets the relay's name, its address and its certificate fingerprint, never the passphrase. Without `/relay address` only this computer's VPN (Tailscale) and local network addresses are listed, never a public one. Listing a relay does not make it reachable: the address has to reach it from where you are.

## Your other devices

`/online attach name` asks for the relay's passphrase the first time; after that the device has its own key, as with a pairing code. Changing the passphrase keeps paired devices. `/relay unpair name` removes one. `/online disconnect` and `/online logout` stop new pairing from the account; devices already paired, and their connections, stay. Too many wrong passphrases are refused for a while.

## The web client

A browser connects only to a relay with a certificate it trusts for the name in `/relay address`. Either give wpmu one with `/relay cert chain.pem key.pem`, or put a TLS proxy (Caddy, nginx, tailscale serve) in front and set only `/relay address`. Paired apps are not affected by either.

## Compatibility

Not a TinyFugue command: a WaypointMU addition. The commands that change anything are yours to type: a trigger, script or paired device is refused.

## See also

[[/relay]], [[squatter-pairing]], [[squatter-settings]], [[/attach]]
