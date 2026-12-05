---
title: First run
topics: first-run, firstrun, getting-started
section: Start here
order: 30
only: tui
---
# First run

Type `wpmu` in a terminal. wpmu needs a real terminal (it will not start with its input or output redirected), and a terminal that handles UTF-8 and, ideally, 24-bit colour.

## What you see

A few banner lines (the version, the copyright, the features built in), then lines saying which library files were loaded, and then the screen:

* the **output window**, which fills most of the terminal and shows what the game sends;
* the **status line**, a bar that shows the current world, a clock and other fields;
* the **input window** at the bottom, where you type. It is three lines tall by default; see [[Windows and the status line]].

Nothing is connected yet. wpmu does not connect to anything until you ask it to.

## First things to try

```
/help newbie          the first steps, and how the help works
/addworld mymud mud.example.com 4000
/connect mymud
/quit                 leave wpmu
```

The next topics explain [[Connecting to a game]] and [[Getting around]].

## What happens at startup

1. wpmu loads its library: TinyFugue's standard library files, which define many of the commands you will use, and then wpmu's own additions.
2. Unless you gave `-f`, it reads your personal startup files: TinyFugue's, the first of `~/.tfrc`, `~/tfrc`, `./.tfrc` or `./tfrc` that exists, then `~/.wpmurc`, which the WaypointMU Client reads too (created the first time as a commented starter). This is where your own settings and macros belong. See [[Configuration and startup files]].
3. It loads your world list (`worlds.tf` in `~/.wpmu`, shared with the WaypointMU Client; a `~/tiny.world` from before is used while there is no `worlds.tf`), so your saved worlds are there ([[Worlds]]).
4. It runs any commands given with `-c`.
5. If you named a world (or a host and port) on the command line, and did not give `-n`, it connects.

```
wpmu mymud                     connect to a saved world
wpmu mud.example.com 4000      connect to a host and port
wpmu -n                        start without connecting
```

The full list of options is in [[Command line and environment]].

## The libraries

The first time you start wpmu on a machine without its script libraries (tf-lib, the help and the others), it lists them with their version, size, licence and source and asks before downloading them into `~/.wpmu/libs`. Answer yes and they are fetched and checked; answer no and wpmu starts with limited TinyFugue compatibility until you run `wpmu --fetch-libs`. `wpmu --libs` shows where each library is found. A release archive or a package may already include them. See [[Libraries]].

## Where to read more

`/help` works inside wpmu: `/help` alone shows a short contents page, `/help newbie` the first steps, `/help topics` the topics by section, and `/help <name>` shows one (a name that is not a topic is searched for). Each page fits one screen; a longer topic goes on in `/help <name>2`. The pages come from the help library, which is installed with the others (the installers include it); without it `/help` tells you to run `/lib install help`. They are the same documentation as the wpmu wiki and the WaypointMU Client's help window.
