---
title: Hooks
topics: hooks, hook, hook events
section: Scripting language
order: 130
---
# Hooks

A hook is a macro that runs when something happens inside the client rather than when a line arrives from the game: you connect, a
world gets new text while it is in the background, you type a command that does not exist, the window changes size. Hooks are how
you greet a world on connect, log in automatically, react to GMCP data or replace a message the client prints.

```
/def -hCONNECT greet = /send say Hello, I'm back!
/def -hDISCONNECT gone = /echo -aCyellow Lost %1. Try /reconnect.
/def -hRESIZE size = /echo The window is now %1 by %2.
```

## Defining a hook

Give [[/def]] the `-h` option with an event name, or use the [[/hook]] shortcut. These two are the same:

```
/def -hLOAD loading = /echo Reading %1
/hook LOAD = /echo Reading %1
```

* Several events: separate them with `|`, as in `-h"CONNECT|DISCONNECT"`. An event list of just `*` means every event.
* A pattern after the event name narrows the hook to events whose arguments match: `-h"CONNECT mud*"` runs only for worlds whose
  names start with `mud`. The pattern uses the macro's matching style (`-m`, by default `%matching`, which is `glob`): see
  [[Patterns]].
* In the body, `%*` is the whole argument text, `%1`, `%2`... the arguments one by one, and `%-1` everything after the first.
* `-w` and `-T` restrict a hook to events that belong to one world or world type, as they do for triggers. An event about a world
  (CONNECT, ACTIVITY...) belongs to that world; any other event belongs to the current world.
* Priority, fall-through (`-F`), shots (`-n`), quiet (`-q`) and conditions (`-E`) work exactly as for triggers:
  [[Priority and fall-through]].

```
/def -h"CONNECT mud*" -n1 first = /echo First connect to %1.
/def -p10 -F -hDISCONNECT -T"tiny.*" note = /echo A MUSH went away.
```

`/hook` with no argument tells you whether hooks are enabled; `/hook off` and `/hook on` set `%hook`. [[/undef and related]] covers
removing hooks (`/unhook`), and [[/listdef and the other lists]] listing them (`/listhook`).

## Messages and attributes

Many events come with a message the client prints, such as `% Connected to mymud.`. The message is shown first, then the hook
bodies run. A hook's display attributes apply to that message, so a hook can restyle it or hide it:

```
/def -ag -hNOMACRO quiet = /echo (%1 is not a command)
/zork
```

prints only `(zork is not a command)`: the gag attribute (`-ag`) hides the usual `% zork: no such command or macro`. In the same
way `/def -aCgreen -hCONNECT` shows the connect message in green, and a hook with attributes but no body just restyles or silences
a message: `/def -ag -hREDEF` hides every "Redefined" warning.

Where the message appears depends on the event:

* **World messages** (CONNECT, DISCONNECT, CONFAIL, ICONFAIL, PENDING, WORLD) go to that world's output. If the world is in the
  background they also raise an alert.
* **Alerts** (ACTIVITY, BGTRIG) are shown as an alert: in wpmu on the status line for `%alert_time` seconds in the style
  `%alert_attr`, or as an ordinary line when the status line is not shown. An alert about a world is cleared when you bring that
  world to the front.
* Everything else is printed in the current output window. NOMACRO, LOADFAIL, REDEF, SHADOW and CONFLICT messages look like other
  error messages: `% ` and the command's name come first.

## Events

Arguments are listed in order; "world" is the world's name. "Language" means the scripting language fires the event itself, so it
behaves the same in every client; "both clients" means wpmu and the WaypointMU Client both fire it.

| event | arguments | when it fires | default message | fired by |
|---|---|---|---|---|
| ACTIVITY | world | the first line arrives in a background world since you last looked at it | `% Activity in world <world>` (alert) | both clients |
| BGTEXT | world | after each line is shown in a background world | none | both clients |
| BGTRIG | world, text | a trigger (not a quiet one) ran on a line from a background world | `% Trigger in world <world>` (alert) | both clients |
| CONFAIL | world, reason | a connection attempt failed | `% Connection to <world> failed: <reason>` | both clients |
| CONFLICT | name | `/def` defined a macro with the name of a builtin command | `warning: macro "<name>" conflicts with the builtin command.` | language |
| CONNECT | world | a connection was established | `% Connected to <world>.` | both clients |
| DISCONNECT | world | the game closed the connection (not when you use `/dc`) | `% Connection to <world> closed by foreign host.` | both clients |
| GMCP | package and data | a GMCP message arrived: the package name, a space, then its JSON | none | both clients |
| ICONFAIL | world, address, reason | one address of a host failed and the next one will be tried | `% Intermediate connection to <world> failed: <reason>` | both clients |
| LOAD | file | a script file is being loaded | `% Loading commands from <file>.` (not with `/load -q`) | language |
| LOADFAIL | file, reason | `/load` could not read a file | `<file>: <reason>` | language |
| LOG | file | a log was started | `% Logging to file <file>` | language |
| LOGIN | world, character, password | right after CONNECT, when `%login` is on and the world has a character (wpmu also wants a password) | none: the library's LOGIN hooks send the login | both clients |
| MORE | none | output was paused by the pager, or `/dokey pause` ran | none | wpmu; `/dokey pause` in both |
| MSDP | name=value | an MSDP variable arrived | none | both clients |
| NOMACRO | name | a command or macro name was not found | `<name>: no such command or macro` | language |
| KEYBOARD | `attached` or `detached` | a keyboard was attached or taken away | none | the client |
| PENDING | world, address | a connection attempt to an address started; wpmu also fires it with just the world while it looks the host name up | `% Trying to connect to <world>: <address>.` or `% Hostname lookup for <world> in progress.` | both clients |
| PREACTIVITY | world | just before a line is shown in a background world that had nothing unseen | none | both clients |
| PROMPT | text | text without a line ending arrived (a prompt): see [[Prompts]] | none; if a hook ran, the prompt counts as handled | both clients |
| REDEF | kind, name | a macro, key binding or world was redefined | `Redefined <kind> <name>` | language |
| RESIZE | columns, lines | wpmu's terminal, or the WaypointMU Client's output area, changed size | none | both clients |
| SEND | text | a line is about to be sent to the game: see below | none | language |
| SHADOW | variable | a local variable hides a global one of the same name | `Warning: Local variable "<name>" overshadows global variable of same name.` | language |
| WORLD | world | the world in front changed | wpmu prints `---- World <world> ----` when `%virtscreen` is off; otherwise none | both clients |
| SQUAT_CONNECT | device, role | a remote client connected to wpmu's squatter | none | wpmu only |
| SQUAT_DISCONNECT | device, role | a remote client disconnected from it | none | wpmu only |
| SQUAT_PAIR | device, role | a new remote client was paired | none | wpmu only |
| GTF_BOOT_DONE | (none) | the start has finished (also named WPMU_BOOT_DONE): libraries, startup files, extensions ([[How the clients start]]) | none | both clients |
| WORLD_READY | world | a world has connected and its scripts are ready | none | both clients |
| WORLD_RENAMED | old, new | a world was renamed, also while it is connected (`/renameworld`, or a world editor); its connection and history now go by the new name | none | both clients |
| VARCHANGE | name, value | a variable was set or unset, at the moment of the `/set` or `/unset`; `value` is empty after `/unset`. A pattern is matched against `name value`, so `hp*` covers a family of names. A set to the value the variable already has fires nothing | none | the WaypointMU Client |
| PANEL_FOCUS | panel, previous | the keyboard focus moved to a panel; `world` stands for the world's own input line | none | wpmu |
| PANEL_OPEN | panel, by | a panel opened, or a hidden one came back; `by` is `user` or `script` | none | wpmu |
| PANEL_CLOSE | panel, by | a panel closed or was hidden; `by` is `user` or `script` | none | wpmu |
| PANEL_ATTENTION | panel, level | a panel asked to be looked at instead of taking the focus; `level` is `activity`, `request` or `urgent` | none | wpmu |

A panel is named by its key, the same name `/winnav list` shows: `client/devtools` for the Developer Tools, `user/panel:<name>` for
a panel made with `/panel`, and the game's or a script's own key for theirs. For example, to note every time you look at the
Developer Tools:

```
/def -h"PANEL_FOCUS client/devtools *" dt = /echo DevTools, from %2
```

`BACKGROUND` is accepted as another name for BGTRIG.

### Events that never fire

These names are accepted by `/def -h` so that older scripts still load, but nothing fires them in either client: BAMF (portals),
KILL and PROCESS (background processes), MAIL (see [[Mail checking]]), PROXY, SHELL, SIGHUP, SIGTERM, SIGUSR1 and SIGUSR2 (see
[[Signals]]) and GMCP_LOGIN. ATCP and OPTION102 are not hook events at all: `/def -hATCP` reports `invalid hook event "ATCP"`.

### The SEND hook

SEND runs before a line of plain text goes to the game: a line you type that does not start with `/`, a line of text in a macro
body, and the text of `/send -h` or `send(text, world, "h")`. If a hook that is not quiet (`-q`) ran, the line is **not sent**: the
hook has taken it over.

```
/def -h"SEND *password*" guard = /echo Not sending that line.
/def t = my password is swordfish
/t
```

prints `Not sending that line.` and sends nothing. A quiet SEND hook (`/def -q -hSEND`) runs and lets the line through.

## Hooks the library defines

The script library ([[The script library]]) does some of its own work with hooks, at the highest priority and with
fall-through, so your hooks still run:

* LOGIN hooks per world type send the login: `connect <name> <password>` for worlds with no type or a MUSH type (`tiny`), the
  name and the password as two lines for LP, Diku and Aber types, and answers to the `login:` and `password:` prompts for telnet
  worlds.
* A CONNECT hook watches the first prompts of a world with no type and, if they look like a telnet login or an unterminated
  prompt, changes the world's type.
* WORLD hooks turn `%lp` on or off to suit the type of the world in front.
* A NOMACRO hook hides the error for a `key_` macro nobody defined (a key the library names but you did not bind).

The WaypointMU Client also has a login template per world in its world editor; when it is left as `connect {name} {password}`
the library's LOGIN hook does the work.

## Limits

`%max_hook` (1000 by default) caps how many hooks may run within ten seconds. Past it, hooks are switched off (`%hook` becomes
off) with a warning; `/hook on` turns them on again. 0 removes the limit. With `%hook` off, events still show their messages; only
the hook bodies are skipped.

## Compatibility

Defining and selecting hooks is TinyFugue-compatible, and so are the events' arguments and messages. The events listed under
"never fire" have nothing to fire them in WaypointMU. GMCP and MSDP hooks exist in both clients; the SQUAT events are wpmu's own.
Lua and JavaScript have their own event systems: [[Lua scripting]], [[JavaScript scripting]].

## See also

[[/hook]], [[/def]], [[Triggers]], [[Priority and fall-through]], [[Telnet and game protocols]], [[Prompts]], [[client]]
