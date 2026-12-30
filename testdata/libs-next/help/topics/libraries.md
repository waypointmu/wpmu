---
title: Libraries
section: Start here
order: 30
---
# Libraries

Some parts of the clients are separate **libraries**, installed next to the program or downloaded. They are kept apart so that each
keeps its own licence and can be updated without a new release of the clients. The standard script library, gtflib, is **not** one
of them: it is part of the program ([[The script library]]).

## The libraries

| library | what it gives you | licence |
|---|---|---|
| cairn-gtf | WaypointMU's own script library: the start-up of both clients ([[How the clients start]]), the world windows and wpmu's panel keys | MIT |
| help | these help pages, for both clients: `/help` and the help window read them from here | GPL-3.0-or-later (WaypointMU's) |
| mudlet-lua | Mudlet's Lua library, for worlds that run Mudlet scripts: [[Mudlet compatibility]] | Mudlet's, the GNU GPL version 2 or later (a few files MIT) |

mudlet-lua is the Mudlet project's own files, unchanged, with their copyright notices: see [[Copyright and licence]].

Earlier releases downloaded TinyFugue's library (tf-lib) and cairn-tf. They are no longer used: an installed copy stays on disk and
is never loaded.

## The first run

At start the client asks only for what it needs to start: cairn-gtf, the library the start-up is written in, and the help. The others
are asked for when something first needs them (below). Each question lists the library with its version, size, licence and the
address it comes from, and nothing is downloaded before you say yes. This is a notice and your consent to the download, not a
licence agreement: you do not have to accept any terms to run the program.

* wpmu asks in the terminal, before its screen opens: `Download now? [Y/n]`.
* The WaypointMU Client shows its **Libraries** dialog: **Download** or **Not now**.

## When a feature first needs a library

| library | asked for when |
|---|---|
| mudlet-lua | you install a Mudlet package (a `.mpackage`, `.zip` or `.xml` file, or one from Mudlet's repository). The client asks which Lua library the package should run on: **Mudlet's own** (the download, with its size and licence; recommended for Mudlet packages) or **WaypointMU's own** (cairn and mudlet-compat). While WaypointMU's own cannot run Mudlet packages yet, the question says so; a package set to it stays installed and waits. The choice is kept with the package, for every world it runs in. A world whose packages need Mudlet's library and do not have it asks again when it loads |

A no is remembered like the others (`/lib install <id>` downloads it later; `/lib decide <id> ask` lets the client ask again).

## Headless and without a terminal

`wpmu --headless` asks nothing. `wpmu --fetch-libs --yes` downloads what it needs to start; libraries asked for on first use are
never downloaded by a headless run: the feature that wanted one falls back as below and names the library once, with the command
that installs it. A Mudlet package installed there is set to Mudlet's library, the recommendation, without downloading it.

Every library is signed. Before one is installed, its signature is checked against the WaypointMU registry and its SHA-256 checksum
against the one the registry lists; a library that fails either check is not installed. Libraries go into `pkgs/<name>/<version>/` in the data folder
(`~/.wpmu/pkgs`; on Windows `%APPDATA%\WaypointMU\pkgs`), and the file `packages.json` next to it records what is installed (older
versions used `libs/` and `libs.lock`; they are moved the first time). Both clients
use the same folder, so a library downloaded by one serves the other.

If you say no, the answer is remembered (in `state.json` in the data folder, shared by both clients) and neither client asks again
at every start. You can download later at any time, and `/lib decide <id> ask` lets the start ask again. (Before `state.json`, a
`libs.declined` file held the answer; it is read once.)

Once a day the clients also look, in the background, for newer versions within the ones they work with, and ask before updating
(`/lib autoupdate` changes that to always or never).

## Downloading later

| client | how |
|---|---|
| either client | type `/lib install <id>`, or `/lib offer missing` to see them first ([[/lib]]) |
| wpmu | from a shell: `wpmu --fetch-libs` for what it needs to start, `wpmu --fetch-libs <id>...` or `--all` for others (add `--yes` to skip the question, for scripts and headless use) |
| the WaypointMU Client | **Tools > Libraries**, or type [[/fetch_libs]] |

`wpmu --libs` lists each library wpmu needs and the folder it is used from, or why it cannot be used.

```
$ wpmu --fetch-libs
wpmu needs these libraries, which are not part of the program:
  cairn-gtf 0.1.0  ...  licence: MIT
...
Download now? [Y/n]
```

When a new client release needs a newer version of a library you already have, the start asks about that one library; until you
install it, the old one is not used. A no is remembered for that range of versions only.

## What works without them

| missing | what happens |
|---|---|
| cairn-gtf | the client starts with the standard library, your startup files and the saved worlds, without WaypointMU's additions (the world windows, the panel keys) and without asking about other libraries: use `/lib` or `--fetch-libs` |
| help | `/help` and the help window say `Help is not installed: /lib install help`; everything else works |
| mudlet-lua | Mudlet compatibility stays off: a world set to Mudlet mode says so once and its Lua runs as ordinary WaypointMU Lua |

## Using a copy somewhere else

You do not need any of these in normal use.

| setting | what it does |
|---|---|
| `~/.wpmu/lib/gtflib/` | your own copy of a file of the standard library, found before the program's |
| `wpmu -L<dir>` | wpmu uses `<dir>` as the standard library's folder, the program's files filling in what it lacks |
| `GTFLIB` (environment) | the same folder, for development |
| `/set mudlet_lua_dir=<dir>` | wpmu uses the copy of mudlet-lua in `<dir>` |

Inside the client, the variable `TFLIBDIR` names the standard library's folder: `/eval /echo %TFLIBDIR`.

See also: [[How the clients start]], [[/lib]], [[The script library]], [[Extensions]], [[Packages]], [[Startup files]].
