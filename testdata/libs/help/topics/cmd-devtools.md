---
title: /devtools
topics: /devtools, /developertools, devtools, developer tools, debug console, protocol inspector
section: Commands
order: 100
---
# /devtools

Open the Developer Tools: a console that runs TF, Lua or JavaScript in a world's live scripts and shows the results as trees you can open, a protocol inspector that shows everything the game and the client say to each other, and a log of every event scripts can see. Both clients have them. `/developertools` is another name for `/devtools`.

## Usage

```
/devtools [-f] [panel]
/devtools close
/devtools eval lang code
/devtools record on|off
/devtools export [file]
```

`panel` is `console`, `net` (the protocol inspector), `events`, `elements`, `sources`, `storage` or `perf`. The tools open as a panel on the right of the game's text; the focus stays on the game's input line until you move in with Ctrl-X n (`-f` opens and moves in at once). `/devtools close` closes the panel from anywhere, and so does Ctrl-X 0 while it has the focus. In the WaypointMU Client, Tools > Developer Tools and Cmd+Alt+I (Ctrl+Alt+I on Windows and Linux) open the same panel; drag its left edge to resize it, and its pop-out button moves it into a window of its own.

## Examples

See what a world's Lua sees:

```
/devtools eval lua gmcp.Char.Vitals
table {3}
  hp = 92
  maxhp = 100
  sp = 40
```

Watch the telnet negotiation from the moment you connect:

```
/devtools record on
/connect mygame
/devtools net
```

Save the session for a bug report, or to play it back in a test:

```
/devtools export
% devtools: saved mygame-20261203-101500.wpcap.zst
```

## The panels

* **Console** runs what you type in the world you pick, in TF, Lua or JavaScript, as you: the same state `/lua` and `/js` use, with the same time limits. Lua and JavaScript results come back as trees: tables, objects and arrays open level by level. Errors show their message and where they happened (`file:line`). Script errors from triggers, timers and packages appear here too, with warnings and notes; filter them by text and level.
* **Network** shows the game's bytes in both directions with the time: text, telnet negotiation (WILL, WONT, DO, DONT with each option's name), subnegotiations (GMCP, MSDP, MSSP, ATCP, TTYPE, NAWS, CHARSET, NEW-ENVIRON), prompts (GA and EOR), and where compression (MCCP) starts and stops. GMCP and the other out-of-band messages open as trees; game interface traffic (CMCP) is marked. Each entry can show its raw bytes. Filter by text or kind, pause, and export.
* **Events** lists the events raised for scripts, from the client (connections, GMCP, telnet options, windows) and from scripts themselves, with their values.
* **Elements**, **Sources**, **Storage** and **Performance** are coming: the window tree with what each piece belongs to; loaded packages, their files, triggers, aliases, timers and keys with how often each fired; each package's stored data; and where time goes.

## Keys

Esc Esc always brings you back to the game's input line, and a line starting with `/` is always a command, even in the Lua or JavaScript console. Ctrl-X n moves into the tools, Ctrl-X m opens their menu, Ctrl-X w changes their size and place: see [[Moving between panels]]. While the tools have the focus:

| Key | Does |
|---|---|
| Tab, Shift-Tab | next or previous panel |
| typing, Enter | Console: its own input line inside the panel; Enter runs the line |
| Up, Down | Console: earlier lines; elsewhere: move between rows |
| Ctrl-Up, Ctrl-Down, PgUp, PgDn | move between rows, scroll |
| Enter on an empty line, Right, Left | open or close a tree row |
| :lua, :js, :tf | Console: choose the language |
| :world name, :clear | Console: choose the world; clear the console |
| / | Network and Events: type a filter inside the panel, Enter applies it |
| Space | pause or resume following new entries |
| c | clear the panel |
| x | export (Network) |
| w | next world (Network, Events) |
| Esc | close the menu or the filter, else back to the game's input |

The prompt in the console shows where a line goes (`lua@mygame›`); the game's input line at the bottom dims while the tools have the focus.

## Debugging

Every script runs in an *execution context*: `tf` (all of TF), `user` (your own global Lua and JavaScript) and `world:<name>` (a world's packages). The Sources panel lists them with their state, the chosen context's scripts, your breakpoints, a paused script's stack and watches, and the source with a gutter: `●` a breakpoint, `◆` a logpoint, `▶` where a script is paused. In the panel, Enter picks a context, script or frame; `b` toggles a breakpoint on the selected line; `c` continue, `n` next line, `s` step into, `o` step out; `x` stops the script; `t` traces calls into the game window.

| Command | Does |
|---|---|
| `/devtools contexts` | the contexts and whether they are idle, running or paused |
| `/devtools scripts [ctx]` | the scripts a breakpoint can name (`lua:…`, `js:…`, `tf:macro/<name>`) |
| `/devtools break <script>:<line> [if <cond>]` | a breakpoint; for a TF macro the number is its statement (`tf:macro/heal:2`) |
| `/devtools break -m <macro>`, `-c <command>`, `-f <function>` | break on a TF macro, every run of a TF command, or a Lua function by name |
| `/devtools log <target> <message>` | a logpoint: prints the message instead of stopping; `{expr}` in Lua and JS, `%var` and `%{expr}` in TF |
| `/devtools breaks`, `/devtools unbreak [id]` | list; remove (all without an id) |
| `/devtools cont`, `step`, `next`, `out` | go on from a pause |
| `/devtools stop [ctx]` | end a paused script; Ctrl-\ stops a script that is running and holding the client |
| `/devtools trace on [kinds]`, `/devtools trace off` | trace TF macros and commands, Lua and JavaScript calls (`tf.macro,tf.command,lua.call,js.call,engine.call`) |

For now a breakpoint stops only a Lua script, and only where it could `wait()`: not inside `pcall`, an iterator or a function the client calls back. Elsewhere, and always in TF and JavaScript, it prints `[would pause]` with the values it would have shown. While a Lua script is paused the rest of the world goes on. A JavaScript breakpoint restarts its package to take effect.

A WaypointMU Client attached to this wpmu can debug its worlds remotely when you allow it: `/set devtools_remote=admin` lets heads paired as admin, `operator` operators too; `off` (the default) nobody.

## Details

* Nothing is recorded until the tools are open, so they cost nothing when closed. `/devtools record on` records from now on even while they are closed (so a connection's first negotiation is kept); `/devtools record off` goes back to recording only while they are open. The protocol inspector keeps the last 20,000 entries.
* What you type while the game has echo off (a password prompt) is never recorded: the entry says something was sent and how long it was. Passwords in `connect name password`, `@password` lines and GMCP logins are hidden too. Exported files say they were redacted.
* An exported capture (`.wpcap.zst`) holds the game's side of the session in order with its timing. It can be played back to the client as if it were the game, which is how test fixtures for packages are made.
* Only you can open the tools; packages and games cannot read them, and the code you run there runs as you.

## See also

[[Moving between panels]], [[/lua]], [[/js and /loadjs]], [[Lua scripting]], [[JavaScript scripting]], [[/scripts]], [[Security and permissions]]
