---
title: What is wpmu
topics: client, wpmu, about, what is wpmu
section: Start here
order: 15
only: tui
---
# What is wpmu

wpmu is WaypointMU's terminal client for MUDs, MUSHes and other text games: a fully compatible TinyFugue-style client. Its interface is like TinyFugue's and your scripts and libraries run as they are, so if you used TinyFugue you are at home from the first line. And it brings you into the modern day: remote relays that keep you connected, real menus and panels, mouse support, 256 and true colour, and the protocols today's games speak. See [[TinyFugue compatibility]].

It shares its engine, scripting language, worlds file and this help with the WaypointMU Client, the desktop app, and is built to work hand in hand with the whole WaypointMU family of clients. The name is the idea: a waypoint is a stop on the way. wpmu can sit on a server that looks forward, between you and the game, holding the connection and relaying you to it.

## Feels like TinyFugue

The screen is laid out like TinyFugue's (output window, status line, input window), the default keys are the same, and TinyFugue's commands, macros, triggers, hooks and functions work as they do there. Next to TinyFugue's language you can script in Lua and JavaScript, and use packages for games that speak GMCP+.

## The best of both worlds

Many players run TinyFugue inside a remote tmux or screen session so the connection to the game stays up for weeks. The catch is that the connection lives in a terminal, so a desktop client can never use it. With wpmu you keep the long-running connection and get the desktop too. Work in your Unix shell as always; when you want a bigger, more immersive screen with desktop tools around it, connect the WaypointMU Client (or another wpmu) to your wpmu as a **remote relay**. Disconnect whenever you like: the relay keeps your connections alive, with your scrollback. See [[Remote relay]] and [[Running in tmux or screen]].

## A real screen

wpmu draws its own screen and stays inside what your terminal can do: menus and forms (`/addworld`, `/listworlds -g`), panels and widgets, immersive game screens, the mouse (wheel to scroll, drag to copy), and 24-bit, 256 or 16 colours or none, chosen from what the terminal reports. See [[Panels and layouts]] and [[Mouse, copying and tmux]].

Connections are modern too: telnet with GMCP, MSDP, MSSP, MCCP2, NAWS, TTYPE/MTTS, CHARSET, EOR/GA and TLS.

## Where to start

* [[Installing wpmu]] and [[First run]]: getting it onto your machine and what happens the first time.
* [[Connecting to a game]]: your first world.
* [[Getting around]]: the screen, scrolling and switching worlds.
* [[Key bindings]]: the keys wpmu understands and how to change them.
* [[Windows and the status line]]: the output window, the input window and the status bar.
* [[Restarting without dropping connections]] and [[Attaching to a headless wpmu]]: keeping your sessions alive.
* [[Remote relay]]: let other devices attach to your connections.

## Finding things

* `/help topics` lists every topic, by section.
* `/help <name>` shows a topic: `/help def`, `/help strlen`, `/help triggers`.
* If a name is not a topic, `/help` searches every topic for it and lists the matches.
* [[Command reference]] lists every command and [[Functions]] every function. The commands only wpmu has are in [[wpmu's own commands|Commands and variables index]].
* `/help copyright` prints the licence of wpmu and the copyright notices of the script library.
