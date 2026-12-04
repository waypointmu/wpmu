---
title: /help
topics: /help, help, /man
section: Commands
order: 100
---
# /help

Read WaypointMU's help: this page and every other one, from inside the program.

## Usage

```
/help [name]
/man [name]
```

## Examples

```
/help
/help def
/help /def
/help strlen()
/help triggers
/help topics
/help world connect
```

## What each form shows

| You type | You get |
|---|---|
| `/help` | The [[Welcome to WaypointMU]] page. |
| `/help name` | The topic with that name. Commands work with or without the slash (`/help def`, `/help /def`); functions with or without the parentheses (`/help strlen`, `/help strlen()`). Case does not matter. |
| `/help topics` or `/help index` | A list of every topic, grouped by section. |
| `/help words` | When no topic has that name, a search of all topics: the topics that mention every one of the words are listed, best match first, so you can pick one. |
| `/help copyright` | The copyright and licence page. In wpmu it also prints the copyright notices themselves: WaypointMU's, and TinyFugue's original notice, which comes with the TinyFugue library (tf-lib). |

## Details

* In wpmu the help is printed in the output window, like any other text, so you can scroll back through it.
* In the WaypointMU Client, `/help` opens the help window at that topic (or at the search results). The window has the same pages, with links you can click and a search box.
* Both clients show the same pages. Each adds a few of its own: its screen and menus ([[client]]), its keys ([[keys]]) and how to install it ([[install]]).
* `/man` is a library command that does exactly what `/help` does.
* Typing `help` (without the slash) while not connected to a world reminds you to use `/help`; once you are connected, `help` goes to the game, which usually has its own help.
* The help is part of the program: it works before any library has been downloaded.

## Compatibility

Same command as in TinyFugue, different pages: WaypointMU shows its own help, written for WaypointMU, not TinyFugue's manual. Every topic name TinyFugue's `/help` knew still finds a page here.

## See also

[[Using the help]], [[Command reference]], [[Functions]], [[Welcome to WaypointMU]]
