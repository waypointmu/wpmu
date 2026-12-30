---
title: /addworld
topics: /addworld
section: Commands
order: 100
---
# /addworld

Defines a world: a name for a game's address, with an optional character and password so the client can log you in.

## Usage

```
/addworld [-pxe] [-Ttype] [-ssrc] name [char pass] host port [file]
/addworld [-Ttype] name
/addworld [-Ttype] DEFAULT [char pass [file]]
/addworld
```

<!-- tui -->
Typed with no arguments, wpmu opens a form to fill in instead; see [[The world form and manager]].
<!-- gui -->
Typed with no arguments, the WaypointMU Client opens its World manager on a new world instead.
<!-- end -->
Run by a script (a macro, a trigger, a hook), `/addworld` alone does what TinyFugue does.

## Options

| Option | Meaning |
|---|---|
| `-Ttype` | the world's type, which decides how the automatic login works (see below) |
| `-x` | connect with TLS (an encrypted connection) |
| `-p` | never use `%proxy_host` for this world |
| `-e` | echo what you send back into the world's window |
| `-ssrc` | the local address to connect from |

## Examples

```
/addworld Cave cave.example.org 4201
/addworld -Ttiny Hub bob swordfish hub.example.org 4000
/addworld -x Secure secure.example.org 4443
/addworld Typhon typhon.example.org 1701 game_type=cobramush
/listworlds -c Hub
```

The last line shows how the world was stored:

```
/test addworld("Hub", "tiny", "hub.example.org", "4000", "bob",
  "swordfish")
```

(It is one line on screen.) Defining a world again with the same name replaces it and says so:

```
/addworld -Ttiny Cave cave2.example.org 4201
% addworld: Redefined world Cave
```

## Details

* `name` may not contain blanks and may not start with `(`; names are compared without regard to case. The arguments are read by position: two words after the name are host and port, four are character, password, host and port.
* Host and port go together: a world with a host but no port is refused (`host and port must be both blank or both non-blank`). A world with neither can be defined, but neither client opens a connection without an address.
* **Types.** The type is free text. The standard library's login hooks look at it: `tiny` (and an empty type) sends `connect char pass`; `lp`, `diku` and `aber` send the character and the password on two lines and turn `%lp` on; `lpp` does the same with `%lp` off; `telnet` waits for `login:` and `password:` prompts. A type may carry a suffix after a dot (`tiny.mush`), so triggers and hooks can tell worlds apart with `-T` patterns. The shortcuts in [[/addtiny and the other world shortcuts]] fill the type in for you.
* **Logging in.** When the connection opens, the client logs in automatically if the world has a character and a password and `%login` is on. `/connect -l` skips it for one connection. In the WaypointMU Client a world can also have a login template, set in its world editor.
* **DEFAULT.** A world named `DEFAULT` supplies the character, password, type and file to worlds that leave them out.
* **file** is the name of a macro file kept with the world. Both clients store and save it, but neither loads it when the world connects; a `CONNECT` hook can do that: `/def -wCave -hCONNECT = /load ~/cave.tf`.
* `-e` and `-s` are stored and saved, but neither client uses them yet.
* A world you add lasts for this session. [[/saveworld]] writes the worlds to your world file, which both clients read at start (see [[Worlds]]). In the WaypointMU Client you usually define worlds in the world manager (Ctrl-O), which saves them for you.
* Passwords are kept in plain text in a world file. When a file you load defines a password and other people can read the file, you get a warning.
* **wpmu settings.** In wpmu, words of the form `name=value` after the address are per-world settings, as [[/worldset]] sets them (`game_type=cobramush`, `lua_mode=mudlet`, `tls=pin`, script limits): the world is defined first, then the settings are saved. Only the setting names wpmu knows are taken this way, so a macro file name with `=` in it still works. TinyFugue has no such words.
<!-- tui -->
* **The form.** In wpmu, `/addworld` alone opens a form with the name, host, port, character, password (shown as dots), type, game type and TLS, and a **Save to** box (on at first) that writes the world to your world file at once. Tab moves through it, Enter adds the world, Esc cancels. Without visual mode, or from a script, `/addworld` alone does what TinyFugue does. See [[The world form and manager]].
<!-- gui -->
* **The World manager.** In the WaypointMU Client, `/addworld` alone opens the World manager on a new world, ready to fill in; **Save** keeps it in your world list. It works the same in a tab attached from a relay: the manager opens in this window.
* **Save to your world file.** When TinyFugue's `WORLDFILE` names a file other than the client's own world list, `worlds.tf` (a `~/tiny.world` you kept, or one your startup file names), the World manager shows **Save to** with that file's name, ticked at first. Saving then also writes the world's line into that file, as [[/saveworld]] does: its old line is replaced (after a rename, the line under its old name) or a new one added, and the rest of the file stays as it was. No password is written there. With `/restrict file` the box cannot be ticked.
<!-- end -->
* `/addworld` typed with no arguments opens the window through a macro of the cairn-gtf library (`cairn-worlds.tf`); with
  arguments, or from a script, it is the ordinary command, `/@addworld`, which calls the `addworld()` function ([[World and
  connection functions]]).
  It returns 1 on success and 0 on failure. A `/def addworld` of your own replaces it ([[/wpmu_dialog]]).

## Compatibility

<!-- tui -->
TinyFugue-compatible, except typed with no arguments, where TinyFugue only prints the usage and wpmu opens its own form.
<!-- gui -->
TinyFugue-compatible, except typed with no arguments, where TinyFugue only prints the usage and the WaypointMU Client opens its World manager.
<!-- end -->
The world's macro file, `-e` and `-s` are kept but not used, and proxies are not supported ([[Connecting through a proxy]]).

## See also

<!-- tui -->
[[The world form and manager]],
<!-- end -->
[[/connect]], [[/world]], [[/listworlds]], [[/saveworld]], [[/worldset]], [[/wpmu_dialog]], [[Game type]], [[Worlds]], [[Connecting to a game]], [[Hooks]]
