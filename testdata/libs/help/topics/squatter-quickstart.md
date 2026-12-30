---
title: Relay quick start
topics: squatter-quickstart, relay-quickstart, squatter quick start
section: Remote access
order: 20
only: tui
---
# Relay quick start

1. `/relay on`

   wpmu creates `~/.wpmu/squatter/` (a TLS certificate and the list of paired devices) the first time and starts listening. It prints the address, for example: `squatter: listening on every interface, port 10328 (public 203.0.113.9, tailscale 100.73.155.123, lan 192.168.1.20). Next: /relay pair ...`
2. `/relay pair`

   Prints a one-time code, valid for 10 minutes, and the TLS fingerprint.
3. In the other display, pair with the address from step 1, port 10328 and the code:
   * in the WaypointMU Client, open the World manager, choose New group, then Relay, choose the type wpmu, and fill in the name, host, port and code;
   * in another wpmu, type `/attach host code` ([[Attaching to a headless wpmu]]).

   Either one shows the certificate's fingerprint: confirm it matches the one printed in step 2 before you trust it. Later connections need no code.

To leave it running while you are away, start wpmu in tmux or screen ([[Running in tmux or screen]]) or use `/detach`.

To start the relay every time, put `/set squatter=on` in your rc file (`~/.wpmurc`). To keep it from being reachable from other machines, see [[Relay address and port]]. Roles and managing devices: [[Pairing devices]].
