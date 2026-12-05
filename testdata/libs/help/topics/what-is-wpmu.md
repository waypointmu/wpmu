---
title: What is wpmu
topics: client, wpmu, about, what is wpmu
section: Start here
order: 15
only: tui
---
# What is wpmu

wpmu is WaypointMU's terminal client: a MUD client that runs in a terminal window, over SSH or on a server. It speaks WaypointMU's TinyFugue-compatible scripting language, so most `.tf` files, worlds, macros and triggers written for TinyFugue work here, and it runs Lua and JavaScript scripts too. wpmu is its own program: it is not TinyFugue. See [[TinyFugue compatibility]].

wpmu shares its engine, its scripting language, its worlds file and this help with the WaypointMU Client, the desktop app.

## Where to start

* [[Installing wpmu]] and [[First run]]: getting it onto your machine and what happens the first time.
* [[Connecting to a game]]: your first world.
* [[Getting around]]: the screen, scrolling and switching worlds.
* [[Key bindings]]: the keys wpmu understands and how to change them.
* [[Windows and the status line]]: the output window, the input window and the status bar.
* [[Restarting without dropping connections]] and [[Attaching to a headless wpmu]]: keeping your sessions alive.
* [[Squatter]]: let other devices attach to your connections.

## Finding things

* `/help topics` lists every topic, by section.
* `/help <name>` shows a topic: `/help def`, `/help strlen`, `/help triggers`.
* If a name is not a topic, `/help` searches every topic for it and lists the matches.
* [[Command reference]] lists every command and [[Functions]] every function. The commands only wpmu has are in [[wpmu's own commands|Commands and variables index]].
* `/help copyright` prints the licence of wpmu and the copyright notice of the tf-lib library.
