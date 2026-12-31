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
| `/worldset` | per-world settings (script limits, game type and more); `/addworld` takes them too | [[/worldset]] |
| `/gametype` | the kind of game a world is (detected, or chosen) | [[Game type]] |
| `/restart`, `/reboot` | replace wpmu, keep connections | [[Restarting without dropping connections]] |
| `/scrollback` | the scrollback kept on disk: status, clear, export | [[Kept scrollback]] |
| `/update` | check for and install a new version | [[Updating wpmu]] |
| `/version` | wpmu's version and copyright | [[Versions and update checks]] |
| `/relay` | the remote relay: `on`, `off`, `list`, `who`, `doctor`, `kick`, `unpair`, `fingerprint`, `port`, `bind`, `name`, `pair`, `passphrase`, `address`, `cert` | [[squatter]] |
| `/online` | Waypoint Online: sign in, list this relay in your account, attach to one of yours | [[/online]] |
| `/relay pair` | print a one-time code to pair a device with the relay | [[squatter-pairing]] |
| `/assume`, `/release` | take control of a relay session, give it back | [[/assume and /release]] |
| `/registry verify` | check wpmu's list of connections | [[/registry]] |
| `/relaymap` | tell a public relay where to look things up | [[/relaymap]] |
| `/status`, `/last`, `/newest`, `/room`, `/vitals`, `/activity`, `/raw`, `/readwidget`, `/announce`, `/bar` | say where you are, what the game last said, what other worlds did and what the widgets show, in screen-reader mode | [[Screen-reader mode]] |
| `/connect -a` | another connection to a world that has one | [[/connect]] |
| `/paths` | where wpmu looks for libraries and what it found | [[/paths]] |
| `/override` | start your own copy of a library file | [[/override]] |
| `/snapregion` | choose where the widgets of a world sit | [[/snapregion]] |
| `/detach` | put wpmu in the background; `wpmu -r` comes back | [[/detach and wpmu -r]] |
| `/attach` | be a display of a headless wpmu | [[Attaching to a headless wpmu]] |
| `/widget`, `/widgets` | arrange the widgets a game offers | [[/widget]] |
| `/inputsize` | the height of the input window | [[/inputsize]] |
| `/emojitype` | turn typed faces into emoji | [[/emojitype]] |
| `/remote` | let a tool on this computer look into wpmu | [[/remote]] |
| `/devtools`, `/developertools` | the Developer Tools panel: console, protocol inspector, events | [[/devtools]] |
| `/winnav` | move between panels; the keys Ctrl-O and Ctrl-X ... call it | [[Moving between panels]] |
| `/lua`, `/loadlua`, `/lua_reload` | run, load and reload Lua | [[/lua]] |
| `/js`, `/loadjs` | run and load JavaScript | [[/js and /loadjs]] |
| `/scripts` | switch every Lua and JavaScript state off | [[/scripts]] |
| `/package` | install and manage packages | [[/package]] |
| `/command`, `/commands` | the addon commands scripts added to the palette | [[/command]] |
| `/emoji`, `/speech`, `/copy` | find emoji, speech to text, copy text to the clipboard | [[/emoji]], [[/speech]], [[/copy]] |
| `/hints` | the hint bar | [[The hint bar]] |
| `/bugreport`, `/diaglog` | collect a bug report, look at the diagnostics log | [[/bugreport]], [[/diaglog]] |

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
| `gametype`, `gametype_info` | [[Game type]] |

## Hooks that wpmu fires

`GMCP` and `MSDP` — [[Hooks]]; `SQUAT_CONNECT`, `SQUAT_DISCONNECT` and `SQUAT_PAIR` — [[Squatter hooks]]. wpmu also fires `WORLD_RENAMED`, `WORLD_READY`, `GTF_BOOT_DONE` and the `PANEL_*` events ([[Hooks]]), and TinyFugue's ordinary hooks, such as `CONNECT`, `DISCONNECT`, `LOGIN`, `ACTIVITY`, `BGTEXT`, `MORE`, `PROMPT` and `RESIZE`.

## Variables

| variables | topic |
|---|---|
| `squatter`, `squatter_*` | [[squatter-settings]] |
| `relay_control*`, `relay_history_*` (a public relay's operator) | [[Control on a public relay]], [[Relay history on a public relay]] |
| `screenreader`, `reader_bar`, `reader_collapse`, `reader_filter`, `reader_announce` | [[Screen-reader mode]] |
| `headless_display` | [[Attaching to a headless wpmu]] |
| `mudlet_lua_dir`, `/worldset` `lua_mode` | [[Mudlet compatibility]] |
| `version`, `TFVERSION`, `TFLIBDIR`, `GTFLIBDIR`, `gtf_front`, `HOME`, `TERM` | [[wpmu variables]] |
| `more`, `isize`, `wrap`, `wrapsize`, `visual`, `alert_attr`, `alert_time`, `textdiv`, `textdiv_str` | [[wpmu variables]] |

## Options and files

[[Command line and environment]] lists the command-line options and environment variables. [[Files and folders]] says where everything lives. [[Telnet and game protocols]] lists the telnet extensions wpmu speaks.
