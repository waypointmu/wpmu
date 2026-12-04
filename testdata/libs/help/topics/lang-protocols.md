---
title: Telnet and game protocols
topics: protocols, protocol, rfc, rfcs, telnet protocol, goahead, eor, end-of-record, prompt protocol, mccp, mccpv1, mccpv2, gmcp, msdp, mssp, ip, ipv4, ipv6, ssl, network protocols, gtf-protocols, wpmu-protocols
section: Scripting language
order: 230
---
# Telnet and game protocols

Both WaypointMU clients connect to games the same way: over TCP, or TLS for encrypted worlds, speaking telnet with the extensions
MU* games use. The game decides which extensions it wants; you do not have to configure any of them. This page lists what is
supported and how scripts see the data the game sends.

## Connections

* **IPv4 and IPv6.** A world's host can be a name or an address of either kind. When a name has several addresses they are tried
  in turn; the PENDING hook fires for each attempt and ICONFAIL for each one that fails ([[Hooks]]).
* **TLS.** A world with the `x` flag ([[/addworld]]), or `/connect -x`, is connected over TLS 1.2 or 1.3, using the host name you
  gave. **Both clients check the server's certificate** (TinyFugue does not): by default it must be valid for that host name; a
  game with a self-signed certificate can be pinned on first use, or checking turned off for that world (`/worldset world tls=pin`
  or `tls=insecure` in wpmu, a dialog in the WaypointMU Client; see [[Connecting to a game]], "Certificates").
  The `%ssl_*` variables are accepted for old scripts and have no effect. wpmu can keep TLS connections open across a restart of the program ([[client]]).
* **Proxies**: [[Connecting through a proxy]].

## Telnet options

| option | what the client does |
|---|---|
| ECHO and SUPPRESS-GO-AHEAD | when the game says it will echo, the client hides what you type (a password prompt) and shows it again afterwards |
| END-OF-RECORD (EOR) and GO-AHEAD (GA) | the text since the last line ending is a prompt and is shown at once: [[Prompts]] |
| TERMINAL-TYPE with MTTS | answers `TINYFUGUE` first (games recognise TinyFugue-style clients by that name), then the terminal type, then `MTTS` and a number listing what the display can do (ANSI, VT100, UTF-8, 256 colours, true colour, TLS), then the client's own name (`WPMU`); the last answer repeats |
| NAWS (window size) | tells the game the width and height of the output when it asks, and again whenever it changes |
| CHARSET | accepts UTF-8 if offered, otherwise ISO-8859-1 or US-ASCII, and uses it both ways: [[Characters and encodings]] |
| NEW-ENVIRON (MNES) | answers `CHARSET`, `CLIENT_NAME`, `CLIENT_VERSION`, `MTTS` and `TERMINAL_TYPE`; never your IP address |
| MCCP version 2 (compression) | decompresses the stream when the game starts it, and returns to plain text when the compressed stream ends |
| GMCP | see below |
| MSDP | see below |
| MSSP | the game's status report (name, players, uptime...) is read and kept |
| MXP (option 91) | links and styles, see below |

Not supported: MCCP version 1, ATCP and option 102 (the `atcp()` and `option102()` functions report that they are not supported
by this client), and any option not in the table: the client refuses it, so the game falls back to plain text.

In GMCP's `Core.Hello` and NEW-ENVIRON's `CLIENT_NAME`, wpmu names itself `wpmu` and the WaypointMU Client `WaypointMU`. As its
terminal type wpmu reports the terminal it runs in (your `TERM`, such as `XTERM-256COLOR`) and its colour depth; the WaypointMU
Client reports `XTERM-256COLOR` with 256 colours and true colour.

## GMCP

GMCP carries structured data (JSON) beside the text: your character's vitals, the room, channels. When the game turns it on, the
client sends `Core.Hello` with its name and version and `Core.Supports.Set` with `Char 1`, `Room 1`, `Comm 1`, `Core 1`, `Group 1`
and `Client.Media 1`. Packages and extensions can add more; while the console protocol is on, `Cobra` is added for it
([[CMCP console protocol]]).

Each message runs the GMCP hook with the package name and the JSON as its argument text:

```
/def -mregexp -h"GMCP ^Char\.Vitals " vitals = /echo Vitals: %-1
```

In wpmu, scripts can also read and send GMCP with `gmcp_get()`, `gmcp_json()`, `gmcp_has()` and `gmcp_send()`:
[[Protocol functions]]. `gmcp_json("")` shows everything the game has sent, which is the first thing to look at when a game's data
seems wrong. Lua and JavaScript scripts get GMCP as events and tables in both clients: [[The Lua API]], [[The JavaScript API]].

## MSDP and MSSP

MSDP sends variables (numbers, strings, lists and tables). Each one runs the MSDP hook with `NAME=value` as its argument. In wpmu,
`msdp_get()` reads the last value of a variable and `msdp_send()` sends commands such as `REPORT` and `LIST`; `mssp_get()` reads a
value from the game's MSSP status report. See [[Protocol functions]].

## MXP and Pueblo

MXP and Pueblo are markup inside the text: clickable links that send a command, menus, colours. Both clients understand them, draw
the links and keep the markup out of what triggers see: triggers match the plain text.

* MXP starts when the game negotiates option 91.
* Pueblo starts when the game sends its Pueblo greeting; the client answers `PUEBLOCLIENT`.
* `%mxp` and `%pueblo` can be `auto` (the default: use it when the game offers it), `on` or `off`. Set them before connecting.

In wpmu, links are underlined: Esc ; selects the newest link and each further Esc ; the one before it, Enter follows it, Esc leaves;
with the mouse on, a click works too. In the WaypointMU Client links are clicked. A send link goes to the game as a typed line,
never as a command.

## Variables

| variable | meaning |
|---|---|
| `mxp`, `pueblo` | auto, on or off, as above |
| `gmcp`, `msdp`, `mccp`, `atcp`, `option102`, `telopt` | accepted for old scripts; the protocols are negotiated regardless |
| `login` | on: log in automatically after connecting (the LOGIN hook) |

## Compatibility

Telnet, EOR and GA prompts, TERMINAL-TYPE, NAWS, CHARSET, MCCP and GMCP and MSDP hooks are TinyFugue-compatible from a game's
point of view. WaypointMU adds NEW-ENVIRON, MSSP, MXP and Pueblo, and drops MCCP version 1, ATCP and option 102.

## See also

[[Connecting to a game]], [[Worlds]], [[Prompts]], [[Characters and encodings]], [[Protocol functions]], [[Hooks]], [[client]]
