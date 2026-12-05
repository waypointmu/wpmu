---
title: License and credits
topics: license, credits, licence, authors
section: About
order: 20
only: tui
---
# License and credits

## wpmu

wpmu's own code is Copyright (C) 2026 Rick Bird, and is free software: you may use, study, change and share it under the terms of the **GNU General Public License, version 3 or (at your option) any later version**. The full text is the file `LICENSE` that comes with wpmu. It comes with no warranty, to the extent the law allows.

## The tf-lib library

wpmu is TinyFugue-compatible: it runs TinyFugue's scripting language, and it is not TinyFugue. The **tf-lib** library, which wpmu downloads separately (or a release archive bundles next to the program), is TinyFugue's own standard library (`stdlib.tf` and the other `.tf` files), unmodified; wpmu loads it at startup. It is not part of the wpmu program and keeps TinyFugue's own copyright and licence notice (the GNU General Public License, version 2 or later): `/help copyright` prints that notice after wpmu's. See [[Copyright and licence]] and [[Libraries]].

This help is wpmu's own: it does not use TinyFugue's manual.

## Other people's work in wpmu

* **gtfparser**, the scripting engine that runs the language, is a separate project by the same author, shared with other programs. It follows the regular-expression behaviour of the [PCRE2](https://www.pcre.org/) project.
* **The CMCP core**, a shared library that implements the console protocol, is also a separate project; wpmu only adds the terminal drawing and the keys.
* **The squatter** is the remote-access server inside wpmu that [[Squatter]] describes. It speaks the protocol of the SquatClient apps.
* wpmu includes a copy of Go's standard `crypto/tls` package with a small patch that lets a TLS connection be carried across a restart. That code is Copyright The Go Authors and is under the BSD license that comes with Go; its license, notice and patent grant files are kept with it. wpmu also uses the Go packages `golang.org/x/crypto`, `golang.org/x/image`, `golang.org/x/sys` and `golang.org/x/term` and the `github.com/coder/websocket` library, under their own licenses.

If you believe something here is credited wrongly or not at all, please say so: [[Reporting a problem]].

See also: [[TinyFugue compatibility]].
