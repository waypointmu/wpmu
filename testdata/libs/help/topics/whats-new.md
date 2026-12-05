---
title: What's new
topics: news, whats-new, what's new, changes
section: Start here
order: 12
---
# What's new

The latest changes to the clients and to this help. [[client]] describes the client you are using.

## The help

* The help is now a package of its own, `help`, installed and updated like the other libraries (see [[Libraries]]). A client without
  it says so and tells you to run `/lib install help`.
<!-- tui -->
* `/help` is a short contents page. Long topics are split into pages (`/help def`, `/help def2`...), each fitting one screen, and
  `/help commands`, `/help topics` and `/help entries` are indexes. When a help page is taller than the window, wpmu pauses with
  "(press space to continue or esc to cancel)".
<!-- end -->

<!-- tui -->
## wpmu 0.1.0-beta2 to beta4

* **Copying in tmux** works again. With tmux's `mouse` off, wpmu leaves the mouse alone over the game's text, so a plain drag and
  Cmd+C work as in your other tmux windows; with it on, wpmu takes the mouse, the wheel scrolls its history and a copy goes
  through tmux to your terminal's clipboard. See [[Mouse, copying and tmux]].
* **World forms.** `/addworld` alone opens a form for a new world and `/listworlds -g` the world manager; both can save to your
  world file. See [[The world form and manager]].
* **Paged help.** `/help` alone shows the contents page, and long topics are split into pages that fit the screen (above).
* **CMCP is a package.** CMCP 0.2 is installed like any package (`/package install cmcp-0.2`); a game gets no consoles until it
  is installed and on for that world. See [[CMCP]].
* **MXP across /restart.** MXP and Pueblo stay on across [[/restart]] and `/update -r`, so a game's links, colours and entities
  such as `&lt;` are still decoded afterwards instead of shown as text.
<!-- gui -->
## Worlds

* `/addworld` with no arguments opens the World manager on a new world, and `/listworlds -g` opens the World manager. Both work
  in a tab attached from a relay too. When TinyFugue's `WORLDFILE` names a file other than the client's `worlds.tf`, the World
  manager offers **Save to** that file. See [[/addworld]].
* CMCP 0.2 is a package you install (`/package install cmcp-0.2`); a game gets no consoles until it is installed and on for that
  world. See [[CMCP]].
<!-- end -->

## Scripting

* Three languages on one engine: the [[TinyFugue-compatible language|The scripting language]], [[Lua|Lua scripting]] and
  [[JavaScript|JavaScript scripting]].
* [[Packages]] add features, settings and commands; a package can be installed for every world or for one.

See also: [[Welcome to WaypointMU]], [[Libraries]].
