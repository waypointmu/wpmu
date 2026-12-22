---
title: Relay address and port
topics: squatter-address, squatter-bind, squatter-port, relay-address, relay-port, relay-bind, squatter address and port
section: Remote access
order: 30
only: tui
---
# Relay address and port

By default the relay listens on every interface (`0.0.0.0`), port 10328. That lets another display reach the machine's public address, its Tailscale address or its LAN address with no setup. `/relay on` lists the addresses it found. Only the machine's own network interfaces are read; nothing is looked up on the internet. A machine behind NAT shows its LAN address: use the router's public address with a port forward, or Tailscale.

| you want | do |
|---|---|
| reachable from anywhere (the default) | nothing |
| only through Tailscale | `/relay bind <the 100.x Tailscale address>` |
| only on this machine (ssh tunnel or VPN) | `/relay bind 127.0.0.1` |
| another port | `/relay port 4444` |
| remember it | `/set squatter_bind=...` and `/set squatter_port=...` in your rc file |

Changes apply at once: the listener restarts, connected displays reconnect and replay, and sessions and paired devices are kept.

If you never set `squatter_port` and another account on the same machine already uses 10328, wpmu takes a free port instead and remembers it; `/relay` shows the port it chose. A port you set yourself is used as set, or the relay does not start.

With `squatter_tls=off` (plain `ws://`, for ssh tunnels only) the default bind is `127.0.0.1`, and a non-loopback bind is refused.

## Reaching a loopback-only relay from another machine

```
ssh -L 10328:localhost:10328 user@this-machine
```

then pair with `127.0.0.1`, port 10328. See also [[Relay security]] and [[Relay settings]].
