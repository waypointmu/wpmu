---
title: Connecting through a proxy
topics: /proxy_connect, /proxy_command, proxy, proxy server, firewall
section: Commands
order: 100
---
# Connecting through a proxy

Some networks only let you reach games through a proxy: a machine you connect to first and then ask to open the real connection. This page explains what WaypointMU supports and how to manage without built-in proxy support.

## What is supported

The scripting language has the TinyFugue variables and library macros for proxies:

| Name | What it is |
|---|---|
| `%proxy_host`, `%proxy_port` | the proxy's address (port 23 by default) |
| `/proxy_command` | the library macro the `PROXY` hook runs once a proxy connection opens: it runs `/proxy_connect`, turns local echo on, then runs the world's `CONNECT` and `LOGIN` hooks |
| `/proxy_connect` | sends `telnet host port` for the world you asked for; redefine it if your proxy wants a different command |
| `/addworld -p` | marks a world that should never use the proxy |

Neither wpmu nor the WaypointMU Client connects through `%proxy_host` at present: setting it has no effect, every world connects directly, and the `PROXY` hook never runs. [[/listsockets]] would mark a proxied connection with `P`; you will not see one.

## Doing it by hand

You can get the same effect by defining the proxy itself as a world and sending the command from a `CONNECT` hook:

```
/addworld gate proxy.example.org 23
/def -wgate -hCONNECT gate_hop = /send telnet mud.example.org 4000
/connect gate
```

When `gate` connects, the hook asks the proxy for the game. Log in by hand, or add a second `/send` to the hook. In your startup file, a hook that also logs in to a TinyMUD-style game looks like this:

```
/def -wgate -hCONNECT gate_hop = \
    /send telnet mud.example.org 4000%; \
    /send connect bob swordfish
```

Many networks that block games allow SSH. An SSH tunnel made outside WaypointMU (for example `ssh -L 4000:mud.example.org:4000 you@gateway`) lets you connect to `localhost 4000` as if the game were on your own machine.

## Compatibility

The variables and macros are TinyFugue-compatible; the proxy connection itself is not supported.

## See also

[[/addworld]], [[/connect]], [[Hooks]], [[Connecting to a game]], [[Troubleshooting]]
