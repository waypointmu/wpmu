---
title: Script security
topics: script security, jail, jails, jailed scripts, /load -jail, permissions of scripts, untrusted scripts
section: Scripting language
order: 280
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# Script security

How to run someone else's script safely, and what the client does for you by itself.

## Your own scripts

What you type and what your startup files define run with your own rights (the `user` rank). Nothing changes for them unless an
administrator has made rules. Packages and text from a server or a link run as `untrusted` and hold only what they were granted.

## Jailing a script

A jail confines a script to one world with only the rights you give it:

```
/load -jail -world mud -grant send,lines,define,hook friend.tf
```

* Without a grant it can compute, use its own variables and macros, and print into its world. Nothing else.
* The usual rights are `send`, `lines`, `define`, `hook`, `timer`, `input` (what you type), `bind` and `net:<host>`.
* It sees only its own world. It cannot switch worlds, open connections or read a password.
* Its macros and variables are private; `/export` makes a name visible to you ([[/grant and /export]]).
* Unloading it removes everything it made ([[/script and /unload]]).

## Text from the game is never code

Text that is substituted (`%*`, `%{name}`, a capture) is not read again as script, so a line such as `%;/quit` stays ordinary text.
That protection ends where **you** run text again: never pass game text to `/eval`, `eval()`, `/quote` or `/repeat`. A trigger
fires with your rights, whoever sent the line.

## Limits of the protection

`/sh` and other processes are full trust: a shell ignores ranks and file rules.

## See also

[[/lane, /allow and /deny]], [[/protect and /lockset]], [[/restrict]], [[Security and permissions]]
