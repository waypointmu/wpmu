---
title: Copyright and licence
topics: copyright, copying, warranty, copy, hawkeye, kkeys, kenkeys, author
section: About
order: 20
---
# Copyright and licence

WaypointMU is free software. You may use it, study it, change it and share it, under the terms of the GNU General Public License.

## WaypointMU

wpmu, the WaypointMU Client, the engine they share and gtfparser, the interpreter of the scripting language, are Copyright (C) 2026
Rick Bird. They are licensed under the **GNU General Public License, version 3 or (at your option) any later version**
(GPL-3.0-or-later).

The full text of the licence comes with the program, in the file `LICENSE`, and is in each source repository:

* [github.com/itsnotyoutoday/wpmu](https://github.com/itsnotyoutoday/wpmu)
* [github.com/itsnotyoutoday/waypointmu-client](https://github.com/itsnotyoutoday/waypointmu-client)
* [github.com/itsnotyoutoday/waypointmu](https://github.com/itsnotyoutoday/waypointmu)

`/version` prints the version and the copyright line of the client you use.

## No warranty

WaypointMU is distributed in the hope that it will be useful, but **without any warranty**, to the extent the law allows: without even
the implied warranty of merchantability or fitness for a particular purpose. The GNU General Public License has the details.

## The libraries

The [[libraries|Libraries]] are not part of the program. Each is downloaded separately (or bundled next to the program by a release
archive or a package) and keeps its own licence and copyright notice:

| library | whose | licence |
|---|---|---|
| tf-lib | TinyFugue's standard library, unmodified | TinyFugue's own licence, the GNU GPL |
| mudlet-lua | Mudlet's Lua library, unmodified | Mudlet's, GPL-2.0-or-later; some third-party files are MIT |
| cmcp-0.2 | WaypointMU's | GPL-3.0-or-later |
| wpmu-ui | WaypointMU's | GPL-3.0-or-later |

**tf-lib** is TinyFugue's own work, distributed separately from WaypointMU under TinyFugue's licence and with TinyFugue's original
copyright notice, which is kept in the library's folder with the licence text (`COPYING`). In wpmu, `/help copyright` prints that
notice. WaypointMU uses the library's files exactly as TinyFugue ships them; TinyFugue's manual is not used, and this help is
WaypointMU's own writing.

**mudlet-lua** is Mudlet's own Lua code with its notice and licence files, used unchanged by worlds in [[Mudlet compatibility]] mode.

The download prompt shows each library's licence before anything is downloaded. That is a notice, not an agreement you have to
accept: the GNU GPL does not restrict running a program.

## TinyFugue

WaypointMU's scripting language is compatible with TinyFugue's. WaypointMU is an independent program: it is not TinyFugue, it is not
made or endorsed by TinyFugue's authors, and they do not support it. The language that so many players still use is theirs, and they
deserve the credit for it. Please send WaypointMU problems to WaypointMU: [[Reporting a problem]].

## Other software WaypointMU uses

| project | used for |
|---|---|
| gopher-lua | the Lua interpreter |
| QuickJS | the JavaScript interpreter |
| Wails, React | the WaypointMU Client's window and interface |
| Go's `crypto/tls` (a copy with a small change, under Go's BSD licence) | wpmu's TLS connections that survive a restart |
| the Go `golang.org/x` packages and other Go libraries | various parts of the program |

Each is under its own licence, which comes with the source. The regular expressions follow the behaviour of the
[PCRE2](https://www.pcre.org/) project. Thanks to the authors and maintainers of all of them.

If you believe something here is credited wrongly or not at all, please say so: [[Reporting a problem]].

See also: [[Libraries]], [[TinyFugue compatibility]], [[Welcome to WaypointMU]].
