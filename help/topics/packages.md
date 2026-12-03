---
title: Packages, Mudlet's repository and extensions
topics: packages, /package, /mudletrepo, /extensions, mudlet packages, mudlet_push, mudlet_max_windows, mudlet_max_nodes, mudlet_ui_rate
section: Scripting
order: 25
---
# Packages, Mudlet's repository and extensions

wpmu installs packages per world: Mudlet's (`.mpackage`, `.zip`, `.xml`) and WaypointMU's own signed `.wpk` world packages. The WaypointMU Client uses the same commands and the same files, so a package installed in one is installed in the other.

| command | does |
|---|---|
| `/package list` | the current world's packages |
| `/package install <name\|file\|url>` | a name is looked up in the WaypointMU registry, then in Mudlet's repository |
| `/package link <folder\|file.xml>` | run a package from your own folder, as Mudlet runs a module: nothing is copied, `/package reload` picks up your edits |
| `/package enable\|disable <name>` | disable removes everything the package made (triggers, aliases, timers, keys, buttons, scripts, event handlers, labels and windows) and keeps it installed |
| `/package reload <name>` | unload it and run it again from its files |
| `/package uninstall <name>` | tells the package (`sysUninstall`), removes everything it made and its folder (a linked folder is left alone) |
| `/package info <name>` | where it came from, its sha256, and what of it is running; for a name no longer installed, whether anything was left |
| `/package update [name]` | newer repository or registry versions, changed files, linked packages reloaded |
| `/package grant <name> fs:write:/profile/<folder>` | let a package use a folder beyond its own (`fs:read:` to read only); `/package revoke` takes it back |
| `/package yes`, `/package no` | answer the question an install asks |
| `/mudletrepo` | Mudlet's public package repository (the list Mudlet's package manager shows) |
| `/mudletrepo search <words>` | search names, titles, authors and descriptions |
| `/mudletrepo info <name>`, `/mudletrepo install <name>` | details (and its page on packages.mudlet.org), or install |
| `/mudletrepo refresh` | fetch the list again (it is kept per world for a day) |

Mudlet packages need Mudlet mode in that world: `/worldset <world> lua_mode=mudlet`. A package installed in a world that is not in Mudlet mode waits until it is. A world with packages starts its Lua when it connects.

Typing (or pasting, or dropping into the terminal) the path of a package file on the input line offers to install it in the current world.

## Trust

Mudlet packages carry no signature. Before one is installed wpmu says so plainly, shows where it came from, its size and sha256, its title, version, author and what it holds, and asks; nothing is written until you answer `/package yes`. A package's scripts may read and write only its own folder (`getMudletHomeDir() .. "/<name>"`) unless you grant more. WaypointMU's `.wpk` packages install only when the registry's signed list names that release and its sha256 matches.

A game can offer its own Mudlet interface (GMCP `Client.GUI`). `/set mudlet_push=never` (the default: one notice, nothing installed), `ask` (the same question as above) or `automatic`; `/worldset <world> mudlet_push=...` for one world.

## Limits

Mudlet interfaces have their own limits, so a broken script cannot swamp wpmu: `mudlet_max_windows` (500 labels, miniconsoles, gauges, user windows... per world), `mudlet_max_nodes` (5000 elements, Geyser's containers included) and `mudlet_ui_rate` (20000 changes a second). A call over one fails with a Lua error naming it; three such hits in a minute turn the world's Mudlet scripts off until `/lua_reload`. Raise them with `/set` or for one world with `/worldset`.

## Keys, clipboard, window layouts

- Mudlet key bindings work for F1-F12 (with Shift, Alt or Ctrl where the terminal reports them) and Alt+letter; other keys stay TinyFugue's.
- `getClipboardText` and `setClipboardText` use your system clipboard (pbcopy/pbpaste, wl-copy/wl-paste, xclip or xsel, Windows' clipboard). Over SSH a copy reaches your own machine's clipboard through the terminal (OSC 52); reading is not possible there.
- `saveWindowLayout()` keeps where user windows are in `~/.wpmu/mudlet/<world>/window-layout.json` (also when the world's Mudlet state stops); a user window opened again goes back there.

## Extensions

| command | does |
|---|---|
| `/extensions` | the client extensions (cmcp-0.2, wpmu-ui): version, where they load from, signed or not, running here, their grants |
| `/extensions off cmcp-0.2` | no CMCP in the current world (`-g`: in every world); `on` turns it back on, `default` follows the global switch again |
| `/extensions reload <id>` | stop and start it |
| `/extensions dev <id> <folder>` | load it from a development folder instead (unsigned; `/extensions dev <id> off` goes back) |
