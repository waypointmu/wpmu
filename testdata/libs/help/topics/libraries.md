---
title: Libraries
topics: libraries, libs, tf-lib, mudlet-lua, cmcp-0.2, library download, --fetch-libs, tf_lib_dir, libs.declined
section: Start here
order: 30
---
# Libraries

Some of what the clients run is not part of the program itself: TinyFugue's standard library, Mudlet's Lua library and the CMCP
console client are separate **libraries**, installed next to the program and loaded when it starts. They are kept apart so that each
keeps its own licence and can be updated without a new release of the clients.

## The libraries

| library | what it gives you | licence |
|---|---|---|
| cairn-tf | WaypointMU's own TF library: the start-up of both clients ([[How the clients start]]) and wpmu's panel keys | GPL-3.0-or-later (WaypointMU's) |
| tf-lib | TinyFugue's standard library: the `.tf` files that define many everyday commands (`/alias`, `/tick`, `/grep`, the world shortcuts, the key bindings...) | TinyFugue's own licence, the GNU GPL |
| help | these help pages, for both clients: `/help` and the help window read them from here | GPL-3.0-or-later (WaypointMU's) |
| cmcp-0.2 | the CMCP console client that draws a game's ship consoles: [[CMCP console protocol]] | GPL-3.0-or-later (WaypointMU's) |
| wpmu-ui | `wpmu.ui`, the toolkit your JavaScript scripts draw their windows and widgets with | GPL-3.0-or-later (WaypointMU's) |
| mudlet-lua | Mudlet's Lua library, for worlds that run Mudlet scripts: [[Mudlet compatibility]] | Mudlet's, the GNU GPL version 2 or later (a few files MIT) |

tf-lib and mudlet-lua are the original projects' files, unchanged, with their own copyright notices: see
[[Copyright and licence]].

## The first run

At start the client asks only for what it needs to start: cairn-tf, the library the start-up is written in, tf-lib and the help. The others
are asked for when something first needs them (below). Each question lists the library with its version, size, licence and the
address it comes from, and nothing is downloaded before you say yes. This is a notice and your consent to the download, not a
licence agreement: you do not have to accept any terms to run the program.

First comes cairn-tf:

* wpmu asks in the terminal, before its screen opens: `Download now? [Y/n]`.
* The WaypointMU Client shows its **Libraries** dialog: **Download** or **Not now**.

cairn-tf then asks about tf-lib from inside the client: wpmu with a line answered by one key (`y`, `n`, Enter), the WaypointMU
Client with a dialog.

## When a feature first needs a library

| library | asked for when |
|---|---|
| cmcp-0.2 | never by a game: it is a package you install, `/package install cmcp-0.2` (see [[CMCP console protocol]]). Until it is installed and active for a world, the client does not tell that game it speaks CMCP, so the game is shown as text. A world whose game is CobraMUSH says once that it may support CMCP |
| wpmu-ui | never on its own: it is installed with a package that needs it. A script that uses `wpmu.ui`'s classes without it gets an error naming `/lib install wpmu-ui` |
| mudlet-lua | you install a Mudlet package (a `.mpackage`, `.zip` or `.xml` file, or one from Mudlet's repository). The client asks which Lua library the package should run on: **Mudlet's own** (the download, with its size and licence; recommended for Mudlet packages) or **WaypointMU's own** (cairn and mudlet-compat). While WaypointMU's own cannot run Mudlet packages yet, the question says so; a package set to it stays installed and waits. The choice is kept with the package, for every world it runs in. A world whose packages need Mudlet's library and do not have it asks again when it loads |

A no is remembered like the others (`/lib install <id>` downloads it later; `/lib decide <id> ask` lets the client ask again).

## Headless and without a terminal

`wpmu --headless` asks nothing. It needs tf-lib before it starts (`wpmu --fetch-libs --yes` downloads it); the libraries above are
never downloaded by a headless run: the feature that wanted one falls back as below and names the library once, with the command
that installs it. A Mudlet package installed there is set to Mudlet's library, the recommendation, without downloading it.

Every library is signed. Before one is installed, its signature is checked against the WaypointMU registry and its SHA-256 checksum
against the one the registry lists; a library that fails either check is not installed. Libraries go into `libs/` in the data folder
(`~/.wpmu/libs`; on Windows `%APPDATA%\WaypointMU\libs`), and the file `libs.lock` next to it records what is installed. Both clients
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
  tf-lib 5.0.8  ...  licence: GPL (TinyFugue)
...
Download now? [Y/n]
```

When a new client release needs a newer version of a library you already have, the start asks about that one library; until you
install it, the old one is not used. A no is remembered for that range of versions only.

## What works without them

| missing | what happens |
|---|---|
| cairn-tf | the client starts in TinyFugue's order (tf-lib, your startup files, the world file), without the panel keys, and asks about no other library: use `/lib` or `--fetch-libs` |
| tf-lib | the client starts and says that TinyFugue compatibility is limited. The language and all built-in commands work; the commands the library defines (`/alias`, `/tick`, `/grep`, `/addtiny` and the rest of the Library section) and its key bindings are missing |
| help | `/help` and the help window say `Help is not installed: /lib install help`; everything else works |
| cmcp-0.2 | games that draw CMCP consoles stay text only, in both clients (wpmu's built-in console screens draw only for a world where cmcp-0.2 is active) |
| wpmu-ui | JavaScript has no `wpmu.ui` classes: using one is an error that names `/lib install wpmu-ui` (the cmcp-0.2 consoles do not need it) |
| mudlet-lua | Mudlet compatibility stays off: a world set to Mudlet mode says so once and its Lua runs as ordinary WaypointMU Lua |

## Using a copy somewhere else

You do not need any of these in normal use; they are for a library you keep in another folder.

| setting | what it does |
|---|---|
| `wpmu -L<dir>` | wpmu uses `<dir>` as the folder of TinyFugue's library |
| `TFLIBDIR` (environment) | the same, for both clients, as in TinyFugue |
| `/set mudlet_lua_dir=<dir>` | wpmu uses the copy of mudlet-lua in `<dir>` |

There is no `tf_lib_dir` variable: for TinyFugue's library use `-L` or `TFLIBDIR`.

wpmu looks for tf-lib in this order: `-L`, `TFLIBDIR`, the library folder its installer put next to the program, a copy bundled by a
package manager (`share/waypointmu/libs` next to the program), then the downloaded copy in the data folder. Release archives and
some packages bundle the libraries this way, so the first run works without a network.

Inside the client, the variable `TFLIBDIR` names the tf-lib folder in use: `/echo %TFLIBDIR`.

See also: [[How the clients start]], [[/lib]], [[The TinyFugue library]], [[Extensions]], [[Packages]], [[Startup files]].
