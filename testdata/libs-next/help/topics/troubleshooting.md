---
title: Troubleshooting
topics: troubleshooting, trouble, faq, problems
section: Reference
order: 20
---
# Troubleshooting

Find the symptom, then try the steps in order. When something is still wrong, [[Reporting a problem]] says what to send.

## The client says TinyFugue compatibility is limited

The TinyFugue library (tf-lib) is not installed, so the commands it defines (`/alias`, `/tick`, `/grep`, the world shortcuts) are
missing. Download it: `wpmu --fetch-libs` from a shell, or **Tools > Libraries** or `/fetch_libs` in the WaypointMU Client. See
[[Libraries]].

wpmu also checks the installed libraries at every start. A message that a library's file "no longer matches" means it was changed or
damaged: remove that library's folder under `~/.wpmu/libs` and fetch it again.

## I cannot connect

1. Check the host and the port. A typing mistake is the usual cause.
2. Try the other TLS setting. A game that offers encryption on one port and plain text on another gives an error, or nothing, on the
   wrong one.
3. "Certificate not trusted" from a game you trust usually means it uses a self-signed certificate. Pin it: `/worldset world
   tls=pin` in wpmu, **Pin and connect** in the WaypointMU Client's dialog. See [[Connecting to a game]], "Certificates".
4. In the WaypointMU Client, a world with a password that fails at once may mean your keychain is locked. Unlock it and try again.
5. Read the message in the world's window: "host not found" is a name problem, "connection refused" means nothing is listening on
   that port, a time-out often means a firewall. [[Connecting through a proxy]] helps behind a firewall.

See [[Connecting to a game]].

## The connection dropped

The world's window (or tab) stays, with the reason. Type [[/reconnect]] there to connect again at the same address and log in again;
in the WaypointMU Client the **Reconnect** button does the same. Nothing reconnects by itself.

## My settings are gone after a restart

Variables are not saved by themselves. Put the `/set` lines, macros and worlds you want in a startup file, and save your worlds with
`/saveworld`. See [[Startup files]].

## My ~/.tfrc is not loaded

* In the WaypointMU Client this is on purpose: it reads `~/.wpmurc` and its own `clientrc`, never `~/.tfrc`. Put `/load ~/.tfrc` in
  `clientrc`.
* In wpmu, check that you did not start it with `-f`, and look for the line `% Loading commands from ...` at the start.
* A file named `~/.tinytalk` is not read; rename it.

## A script from TinyFugue does not work

1. `/load` it and read the messages. `no such command or macro` names what is missing: perhaps a library command, which needs tf-lib
   (above).
2. `/list name` shows a macro as the client has it.
3. Check [[TinyFugue compatibility]] and [[Commands that are not supported]] for known differences.
4. Anything else is a WaypointMU problem worth reporting, with the smallest script that shows it.

## A trigger does not fire

* Test the pattern against a line by hand. For a glob pattern, `/echo $["A dragon arrives." =/ "*dragon*"]` prints `1` when it
  matches; for a regexp, `/echo $[regmatch("dra(g)on", "A dragon arrives.")]` prints a number above 0.
* A glob pattern matches the whole line: `*dragon*`, not `dragon`.
* A trigger with a higher priority that is not fall-through stops the others. [[/listtrig]] shows your
  triggers with their priorities. See [[Priority and fall-through]].
* A trigger limited to a world (`-w`) does not run in the others.
* [[Debugging scripts]] has more ways to see what a script does.

## A Lua or JavaScript script stopped

* `/scripts on` turns Lua and JavaScript back on if they were switched off (`/scripts on -w world` for one world).
* A script that keeps breaking its time or memory limits is switched off, and the output says so. The limits are per world: in wpmu
  [[/worldset]], in the WaypointMU Client Preferences > Advanced. See [[/scripts]].
* A permission you denied stays denied for that world until you revoke the answer: see [[Security and permissions]].

## Colours look different from another client

The 16 basic colours (red, green, yellow and their bright versions) are not fixed shades: every terminal and every theme chooses its
own, so the same game looks different in different programs. Colours from the 256-colour palette and `#rrggbb` truecolour are exact.

* wpmu draws with your terminal's colours. On a terminal without 24-bit colour, colours are mapped to the nearest it has.
* The WaypointMU Client uses its theme: choose another, raise **Minimum contrast**, or try **Bold text uses bright colours** in
  Preferences.

## Accents and symbols look wrong

The game probably sends a different charset than the one in use. Type `/charset` to see which one the connection uses and how it was
found, and try `/charset latin1` (or the game's charset) for this connection. If that fixes it, set the world's **Encoding** to the same
charset (or `/charset -w latin1`). In wpmu, make sure
your terminal and locale use UTF-8. See [[Characters and encodings]].

## Box-drawing characters show as plain ASCII (wpmu)

When none of `LANG`, `LC_ALL` or `LC_CTYPE` says UTF-8, wpmu draws its frames and console screens with ASCII. Set a UTF-8 locale,
for example `export LANG=en_US.UTF-8`.

## wpmu will not start

* "standard input and output must be a terminal": wpmu needs a real terminal. Use `wpmu --headless` for a copy with no terminal.
* An unknown option stops it with the usage line; `wpmu -h` prints the options.

## Some keys do nothing (wpmu)

Terminals and tmux often keep Shift-Arrow, Alt-Arrow and some function keys to themselves. Try another key, or bind your own with
`/bind`. When a console screen is up and its mouse support is on, your terminal's own text selection needs Shift (Option in iTerm and
Terminal.app). See [[keys]] and [[/bind and /unbind]].

## Ctrl-B and Ctrl-F do not scroll

On the input line they move the cursor back and forward one character, as in TinyFugue. Use Page Up and Page Down to scroll. See
[[keys]].

## The output stopped moving

* wpmu: the pager is holding output (`--More--` in the status line). Press Tab or Page Down to go on, or `/set more=off`. See
  [[Screen, paging and scrolling]].
* The WaypointMU Client: you scrolled up, so it paused to let you read. Press End to return to live output, or turn off **Pause output
  when scrolled up** in Preferences.

## Lines I typed are missing from history

Neither client keeps a line typed while a password prompt is up (the game has turned echo off). The WaypointMU Client also never
keeps lines that look like logins or password changes (`connect name password`, `@password ...`) in its saved history. History is
kept per world. See [[History]].

See also: [[Reporting a problem]], [[Debugging scripts]], [[client]].
