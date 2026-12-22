---
title: Welcome to WaypointMU
topics: intro, introduction, welcome, me, newbie, user, interface, typing
section: Start here
order: 10
---
# Welcome to WaypointMU

WaypointMU is a client for MU* games: MUDs, MUSHes, MUCKs, MOOs and the other text worlds you reach over the network. You type, the
game answers, and the client helps: it remembers your games, logs you in, colours and hides lines for you, and runs your scripts.

## One engine, several clients

WaypointMU comes in several forms. They run the same engine, so your scripts and libraries work in any of them.

| client | what it is |
|---|---|
| wpmu | a terminal client: it runs in any terminal window, over ssh too, and looks and behaves like TinyFugue |
| the WaypointMU Client | a desktop app with tabs, a world manager, preferences, menus and a help window |
| the web client | WaypointMU in a browser tab: the same tabs and menus, with accounts, cloud sync and games that keep running on a relay while you are away |

<!-- tui -->
wpmu and the WaypointMU Client share one data folder (`~/.wpmu`; on Windows `%APPDATA%\WaypointMU`), so a world you save in one shows up in the other, and a
library one of them downloaded serves both. [[client]] describes the client you are using, and [[install]] explains how to install
it.
<!-- gui -->
wpmu and the WaypointMU Client share one data folder (`~/.wpmu`; on Windows `%APPDATA%\WaypointMU`), so a world you save in one shows up in the other, and a
library one of them downloaded serves both. [[client]] describes the client you are using, and [[install]] explains how to install
it.
<!-- end -->

## How you use it

Anything you type that does not start with `/` goes to the game. A line that starts with `/` is a command to the client:

```
/addworld mygame game.example.org 4201
/connect mygame
say Hello, everyone!
/echo This line is only for me.
/quit
```

The commands, and the scripts you write with them, use WaypointMU's **TinyFugue-compatible** language. If you have used TinyFugue,
your macros, triggers, hooks and library files work here. Next to it you can script in [[Lua|Lua scripting]] and
[[JavaScript|JavaScript scripting]].

## How the help is organised

<!-- tui -->
`/help` alone shows a short contents page, and `/help intro` this one. `/help <name>` shows a topic:
<!-- gui -->
`/help` alone shows this page. `/help <name>` shows a topic:
<!-- end -->
a command (`/help /def`), a function (`/help strlen()`) or an idea
(`/help triggers`). [[Using the help]] explains the rest. The topics are grouped in sections:

| section | what is in it |
|---|---|
| Start here | the first steps: worlds, connecting, startup files, libraries |
| Commands | one page for each command, from `/addworld` to `/while` |
| Functions | the functions you use in expressions, grouped by kind |
| Scripting language | how macros, triggers, hooks, patterns, variables and expressions work |
| Library | the commands TinyFugue's library adds: aliases, tick timers, text tools and more |
| Lua and JavaScript | the other two scripting languages and their API |
| Reference | troubleshooting, the glossary, TinyFugue compatibility |
| About | reporting a problem, copyright and licences |

## Good first topics

* [[Connecting to a game]]: save a game as a world and connect to it.
* [[Worlds]]: what a world is and where the list is kept.
* [[Startup files]]: the files of commands the client runs every time it starts.
* [[Libraries]]: the parts that are downloaded on first run, and what works without them.
* [[Macros]] and [[Triggers]]: make the client do things for you.
* [[The scripting language]]: an overview of the language.
* [[Command reference]]: every command on one page.
* [[Troubleshooting]]: when something does not work.
* [[TinyFugue compatibility]]: for people who already know TinyFugue.

See also: [[Using the help]], [[Glossary]], [[Copyright and licence]].
