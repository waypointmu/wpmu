---
title: Worlds
topics: worlds, sockets, socket, worlds.tf, world-files, world file, worldfile, world definitions
section: Start here
order: 40
---
# Worlds

A **world** is a game you have given a name: its host and port and, if you like, the character and password to log in with. You
connect to a world by its name, and scripts can be limited to one world. A world's connection, while it is open (or after it has
closed and you have not left it yet), is called a **socket**.

## Defining worlds

```
/addworld mygame game.example.org 4201
/addworld mygame Alice secret game.example.org 4201
/addworld -x safe game.example.org 4202
```

The first line defines a world with only an address. The second adds a character and a password: the client then logs in for you
when it connects. The third uses an encrypted (TLS) connection. Defining a world with a name that already exists replaces it.

| command | what it does |
|---|---|
| [[/addworld]] | define or redefine a world |
| [[/listworlds]] | list the worlds you have defined |
| [[/renameworld]] | give a world another name |
| [[/unworld and /purgeworld]] | forget one world, or every world matching a pattern |
| [[/saveworld]] | write your worlds to the world file |
| `/loadworld` | read the world file again ([[/load and related]]) |
| [[/worldset]] | per-world settings that TinyFugue has no place for (wpmu) |

A world also has a **type**, which decides how the client logs in and how it treats prompts. The library's shortcuts
[[/addtiny and the other world shortcuts]] set it for you. An ordinary (or `tiny`) world logs in by sending
`connect <character> <password>`; an `lp`, `lpp`, `diku` or `aber` world sends the character and the password on two lines; a
`telnet` world does not log in. See [[Connecting to a game]] and [[Prompts]].

In the WaypointMU Client you can also manage worlds in the **world manager** (Ctrl-O, Cmd-O on macOS), which has fields for things
TinyFugue's world records have no room for: a group, notes, a login template, a layout, the text encoding, local echo and whether to
connect when the app starts. See [[client]].

## The world file

The world file keeps your worlds between sessions. It is `worlds.tf` in the data folder (`~/.wpmu/worlds.tf`; on Windows
`%APPDATA%\WaypointMU\worlds.tf`), and **both clients share it**: a world saved in one appears in the other.

* `/saveworld` writes every world to it, and `/loadworld` reads it.
* It is a plain text file of TinyFugue commands, one world per line, so you can read it and edit it by hand.
* Both clients load it when they start, so the worlds you saved are always there. wpmu loads it after your startup files; you do not
  need a `/loadworld` line in them (one does no harm).
* The macro `WORLDFILE` names the file. Define it again in a startup file to use another one: `/def WORLDFILE = ~/mine.world`. The
  function `worldfile()` returns its full path.

If you used TinyFugue before and have a `~/tiny.world` but no `worlds.tf` yet, wpmu keeps using `~/tiny.world` and moves nothing. To
share your worlds with the WaypointMU Client, save them once into the shared file: `/saveworld ~/.wpmu/worlds.tf`.

## Passwords

A world defined with `/addworld` keeps its password in the world file, in plain text, so wpmu writes that file readable by you alone.
Do not share it.

The WaypointMU Client keeps the passwords of the worlds you edit in its world manager in your operating system's keychain (the macOS
Keychain, the Windows Credential Manager or the Secret Service on Linux), never in the world file. A password wpmu stored in the world
file is still read and used. If the keychain cannot be reached, connecting to a world that needs a password fails with an error rather
than sending an empty password.

## The client's own fields

The world file holds only what TinyFugue's world records hold: name, type, character, password, host, port, flags such as TLS and the
macro file. Settings that have no place there are kept beside it, under the world's name, so the world file stays plain TinyFugue:

| client | where | what |
|---|---|---|
| wpmu | `worldsets.tf` in the data folder, written by [[/worldset]] | script limits, Lua mode, the CMCP presentation, the TLS certificate check and other per-world settings |
| the WaypointMU Client | its settings file, `client.json` | group, notes, login template, layout, encoding, the TLS certificate check and the rest |

Saving the world list in either client does not lose the other's fields.

## Several worlds at once

You can be connected to many worlds at the same time. Each has its own window of output: in wpmu one window per world, of which you see
the one in front; in the WaypointMU Client one tab per world. What you type goes to the world in front.

| command | what it does |
|---|---|
| [[/connect]] | open a connection; it comes to the front |
| `/connect -b name` | connect in the background |
| [[/fg and /bg]] | bring a world to the front, or send it to the back |
| [[/listsockets]] | list the open connections |
| [[/dc]] | disconnect |
| [[/world]] | connect, or bring an already connected world to the front |

In wpmu, Esc `{` and Esc `}` step to the previous and next world, and the status line flags activity in a world you are not looking at.
In the WaypointMU Client, Alt-1 to Alt-9 and Ctrl-Tab switch tabs, and a badge counts unread lines.

## When a connection ends

A connection that ends (you typed `/dc`, the game closed it, or it never succeeded) leaves its window and its text in place, so you can
read what happened.

* In wpmu it is a **dead socket**: `/listsockets` marks it `!` and the status line shows `!name` while it is in front. wpmu forgets it
  once you have looked at it and moved to another world. Connecting to the same world again brings the old window back, old text above
  new.
* In the WaypointMU Client the tab stays, with a strip saying **Disconnected**, when and why, and the buttons **Reconnect** and
  **Close tab**.

[[/reconnect]] connects a world again at the address it last used, in both clients. It also reaches a world you opened with
`/connect host port`, which has no name to `/connect` to. A world that only existed for one `/connect host port` is forgotten
completely in wpmu when its connection is gone.

See also: [[Connecting to a game]], [[World and connection functions]], [[Hooks]], [[Startup files]].
