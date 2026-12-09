---
title: Commands and variables index
topics: gtf-commands, gtf-index, command-index, wpmu-commands, wpmu-index
section: Reference
order: 10
only: tui
---
# Commands and variables index

What wpmu itself provides, with a pointer to the topic that explains it. Everything else you type with a `/` (`/def`, `/connect`, `/set`, `/recall` ...) is WaypointMU's TinyFugue-compatible language, shared with the WaypointMU Client: look it up with `/help <command>`, or browse the [[Command reference]].

## Commands added by wpmu

| command | does | topic |
|---|---|---|
| `/panel` | define panels around the output window | [[Panels and layouts]] |
| `/layout` | named sets of panels | [[Panels and layouts]] |
| `/canvas` | drawing surfaces | [[Canvases and sprites]] |
| `/sprite` | vector pictures (experimental) | [[Canvases and sprites]] |
| `/cmcp` | console protocol screens and settings | [[CMCP keys and commands]] |
| `/worldset` | per-world settings (script limits, game type and more); `/addworld` takes them too | [[/worldset]] |
| `/gametype` | the kind of game a world is (detected, or chosen) | [[Game type]] |
| `/restart`, `/reboot` | replace wpmu, keep connections | [[Restarting without dropping connections]] |
| `/scrollback` | the scrollback kept on disk: status, clear, export | [[Kept scrollback]] |
| `/update` | check for and install a new version | [[Updating wpmu]] |
| `/version` | wpmu's version and copyright | [[Versions and update checks]] |
| `/squatter` | the remote-access server | [[Squatter]] |
| `/pair` | pair a device with the squatter | [[Pairing devices]] |
| `/detach` | put wpmu in the background; `wpmu -r` comes back | [[/detach and wpmu -r]] |
| `/attach` | be a display of a headless wpmu | [[Attaching to a headless wpmu]] |
| `/widget`, `/widgets` | arrange the widgets a game offers | [[/widget]] |
| `/inputsize` | the height of the input window | [[/inputsize]] |
| `/emojitype` | turn typed faces into emoji | [[/emojitype]] |
| `/remote` | let a tool on this computer look into wpmu | [[/remote]] |
| `/devtools`, `/developertools` | the Developer Tools panel: console, protocol inspector, events | [[/devtools]] |
| `/winnav` | move between panels; the keys Ctrl-O and Ctrl-X ... call it | [[Moving between panels]] |

## Macros that come with wpmu

| macro | does | topic |
|---|---|---|
| `/sidebar [off]` | show or hide the stock sidebar | [[Panels and layouts]] |
| `/panelhp name HPVAR MAXVAR` | a one-line health gauge on top | [[Panels and layouts]] |
| `/ver` | the TinyFugue release wpmu is compatible with | [[/version]] |

## Functions added by wpmu

| function | topic |
|---|---|
| `gmcp_get`, `gmcp_json`, `gmcp_has`, `gmcp_send` | [[Functions]] |
| `msdp_get`, `msdp_send`, `mssp_get` | [[Functions]] |
| `term_width`, `term_height`, `worldfile`, `gtf_startup` | [[Functions]] |
| `gmcp`, `msdp` (send, as in TinyFugue) | [[Functions]] |

## Hooks that wpmu fires

`GMCP` and `MSDP` — [[Hooks]]; `SQUAT_CONNECT`, `SQUAT_DISCONNECT` and `SQUAT_PAIR` — [[Squatter hooks]]. wpmu also fires TinyFugue's ordinary hooks, such as `CONNECT`, `DISCONNECT`, `LOGIN`, `ACTIVITY`, `BGTEXT`, `MORE`, `PROMPT` and `RESIZE`.

## Variables

| variables | topic |
|---|---|
| `squatter`, `squatter_*` | [[Squatter settings]] |
| `headless_display` | [[Attaching to a headless wpmu]] |
| `cmcp`, `cmcp_*` | [[CMCP settings]] |
| `mudlet_lua_dir`, `/worldset` `lua_mode` | [[Mudlet compatibility]] |
| `version`, `TFVERSION`, `TFLIBDIR`, `GTFLIBDIR`, `HOME`, `TERM` | [[wpmu variables]] |
| `more`, `isize`, `wrap`, `wrapsize`, `visual`, `alert_attr`, `alert_time`, `textdiv`, `textdiv_str` | [[wpmu variables]] |

## Options and files

[[Command line and environment]] lists the command-line options and environment variables. [[Files and folders]] says where everything lives. [[Telnet and game protocols]] lists the telnet extensions wpmu speaks.
