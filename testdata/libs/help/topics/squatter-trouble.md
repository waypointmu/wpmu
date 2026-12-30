---
title: Relay troubleshooting
topics: squatter-trouble, squatter-troubleshooting, relay-trouble, relay-troubleshooting
section: Remote access
order: 100
only: tui
---
# Relay troubleshooting

`/relay` shows the state. Then:

* **State `error` with "address already in use"**: another program uses the port. `/relay port <other>`, then `/relay on`.
* **It listens but the other display cannot connect**: check the address (`/relay on` lists them), a firewall or router, and that you use the right port. On a machine behind NAT use Tailscale or a port forward ([[Relay address and port]]).
* **"plain ws:// is only allowed with a loopback bind"**: `squatter_tls=off` needs `/relay bind 127.0.0.1`.
* **The fingerprint the other display shows is not the one wpmu printed**: do not pair; check you reached the right machine ([[Pairing devices]]).
* **The pairing code is rejected**: it works once and expires after `squatter_pair_ttl` seconds; run `/relay pair` again.
* **A display shows text twice or with stamps in the text**: those lines are from your client's own output; see [[What remote clients see]].
* **Nothing happens at all after a restart**: `/set squatter=on` may be missing from your rc file; `/relay on` starts it now.
