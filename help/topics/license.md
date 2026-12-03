---
title: License and credits
topics: license, credits, licence, authors
section: About
order: 20
---
# License and credits

## wpmu

wpmu's own code is Copyright (C) 2026 Rick Bird, and is free software: you may use, study, change and share it under the terms of the **GNU General Public License, version 3 or (at your option) any later version**. The full text is the file `LICENSE` that comes with wpmu. It comes with no warranty, to the extent the law allows.

## TinyFugue

[TinyFugue](https://tf.tcp.com/~hawkeye/tf/) was written by Ken Keys, with contributors, and is released under the GNU General Public License, version 2 or later. wpmu is not TinyFugue, is not made by its authors and is not supported by them. It is inspired by TinyFugue and aims to stay compatible with it: that is where its scripting language, commands, macros, library and many of its key bindings come from, and TinyFugue's authors deserve the credit for the language that so many players and game builders still use.

Two things wpmu uses are TinyFugue's own work, unmodified, and are not part of the wpmu program: they come in the **tf-lib** library, which wpmu downloads separately (or a release archive bundles next to the program):

* the **standard library** (`stdlib.tf` and the other `.tf` files), which wpmu loads at startup;
* the **manual** (`tf-help`), which `/help` consults after wpmu's own topics, and always says so when it shows text from it.

They keep TinyFugue's own copyright and license notice (the GNU General Public License, version 2 or later, the same family of license as wpmu): `/help copyright` shows it, after wpmu's. The library's `TF-NOTICE.md` records the same.

## Other people's work in wpmu

* **gtfparser**, the scripting engine that runs the language, is a separate project by the same author, shared with other programs. It follows the regular-expression behaviour of the [PCRE2](https://www.pcre.org/) project.
* **The CMCP core**, a shared library that implements the console protocol, is also a separate project; wpmu only adds the terminal drawing and the keys.
* **The squatter** is the remote-access server inside wpmu that [[Squatter]] describes. It speaks the protocol of the SquatClient apps.
* wpmu includes a copy of Go's standard `crypto/tls` package with a small patch that lets a TLS connection be carried across a restart. That code is Copyright The Go Authors and is under the BSD license that comes with Go; its license, notice and patent grant files are kept with it. wpmu also uses the Go packages `golang.org/x/crypto`, `golang.org/x/image`, `golang.org/x/sys` and `golang.org/x/term` and the `github.com/coder/websocket` library, under their own licenses.

If you believe something here is credited wrongly or not at all, please say so: [[Reporting a problem]].

See also: [[wpmu and TinyFugue]].
