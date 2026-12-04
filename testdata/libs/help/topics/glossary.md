---
title: Glossary
topics: glossary, terms
section: Reference
order: 30
---
# Glossary

Short explanations of the words this help uses, and of a few you meet in MU* games.

## The clients

**wpmu**: the WaypointMU terminal client. It runs in a terminal window and looks and behaves like TinyFugue.

**The WaypointMU Client**: the WaypointMU desktop app, with tabs, a world manager, preferences and a help window.

**Engine**: the part both clients share: connections, the scripting languages, the protocols. Because it is shared, worlds, scripts
and libraries work the same in both.

**gtfparser**: the interpreter of WaypointMU's TinyFugue-compatible language, used by both clients.

**Data folder**: where the clients keep their files: `~/.wpmu` (on Windows `%APPDATA%\WaypointMU`). Both clients use the same one.

**Startup file**: a script the client runs every time it starts: `~/.tfrc` (wpmu), `~/.wpmurc` (both) and `clientrc` (the
WaypointMU Client). See [[Startup files]].

**Library**: a part of the client that is downloaded separately rather than built into the program: tf-lib, cmcp-0.2, wpmu-ui and
mudlet-lua. See [[Libraries]].

**tf-lib**: TinyFugue's standard library, its `.tf` files, unchanged. See [[The TinyFugue library]].

**Extension**: a script that adds a feature to the client, such as cmcp-0.2 for CMCP consoles. See [[Extensions]].

**Package**: a bundle of scripts you install from a package source, for a game or a feature. See [[Packages]].

**Grant**: a permission you allowed a script or package, such as reaching a network address. See [[Security and permissions]].

## Worlds and connections

**World**: a game with a name: host, port and, optionally, a character and password. See [[Worlds]].

**World file**: the file that keeps your worlds between sessions, `worlds.tf` in the data folder, shared by both clients.

**World type**: how the client logs in to a world and treats its prompts: `tiny`, `lp`, `diku`, `telnet` and so on.

**Socket**: one connection to a world. A **dead socket** is one whose connection has ended but whose window is still there.

**Foreground world**: the world in front, which receives what you type. The others are in the **background**.

**Session**: one connection with its window or tab, live or ended.

**TLS**: encryption for the connection to the game (sometimes called SSL).

**Telnet**: the protocol under most game connections; its options negotiate things like echo, window size and compression.

## Scripting

**Command**: a line starting with `/`, run by the client instead of being sent to the game.

**Builtin**: a command or function the language itself provides, as opposed to one a macro defines.

**Macro**: a named list of commands, made with `/def` and run as `/name`. See [[Macros]].

**Trigger**: a macro that runs when a line from the game matches its pattern. See [[Triggers]].

**Hook**: a macro that runs when something happens, such as connecting or disconnecting. See [[Hooks]].

**Pattern**: the text a trigger or hook looks for: a **glob** (`*` any text, `?` one character), a **regexp** (regular expression) or
a **simple** pattern (the text itself). See [[Patterns]].

**Gag**: hiding a line from the game. **Hilite**: showing it in a colour or style.

**Attribute**: (in scripts) the colour and style of text, such as bold or red. See [[Display attributes and colours]].

**Priority**: which of several matching triggers runs first. **Fall-through**: a trigger that lets the others run as well. See
[[Priority and fall-through]].

**Variable**: a named value, set with `/set` and read as `%name`. See [[Variables]].

**Substitution**: the `%...` and `$[...]` forms that are replaced by values when a command runs. See [[Substitution]].

**Expression**: arithmetic, comparisons and function calls inside `$[...]`, `/test` or `/if (...)`. See [[Expressions]].

**Process**: a command that repeats on a timer, made with `/repeat` or `/quote`. See [[Timers and processes]].

**Lua** and **JavaScript**: the two other scripting languages both clients run, in a sandbox. See [[Lua scripting]] and
[[JavaScript scripting]].

## In the window

**Output window**: where the game's text appears. **Input line**: where you type.

**Status line**: the bar that shows the world, the time and other fields. See [[The status line]].

**Scrollback**: the earlier lines you can scroll back to.

**Pager**: wpmu's `--More--` pause, which stops the output after a screenful. See [[Screen, paging and scrolling]].

## Games and protocols

**MU games**: MUDs, MUSHes, MUXes, MUCKs, MOOs and other text games you play over the network, often written MU* for short.

**MUSH**: a kind of MU* in which players build objects and program them inside the game.

**Softcode**: programs written inside a MUSH by its players, as opposed to the server's own code.

**dbref**: the number of an object in a MUSH, written with a hash sign: `#123`.

**Attribute** (in a MUSH): a named piece of text stored on an object, such as a description. Not the same as a text attribute.

**Prompt**: a line the game sends without ending it, waiting for your answer. See [[Prompts]].

**GMCP**, **MSDP**: channels games use to send data (health, room, exits) beside the text. **MSSP**: a game's description of itself.
See [[Telnet and game protocols]].

**MCCP**: compression of the connection.

**MXP**, **Pueblo**: markup a game can send for links, colours and styles.

**CMCP**: the console protocol some games use to describe ship consoles, drawn as gauges, radar and buttons. See
[[CMCP console protocol]].

**Mudlet**: another MU* client; WaypointMU can run Mudlet's Lua scripts and packages. See [[Mudlet compatibility]].

**TinyFugue**: the classic terminal MU* client whose scripting language WaypointMU is compatible with. See
[[TinyFugue compatibility]].

See also: [[Welcome to WaypointMU]], [[Using the help]].
