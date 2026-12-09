---
title: TinyFugue compatibility
topics: tinyfugue, tf, compat, compatibility, differences, tf-compat, tf-differences
section: Reference
order: 40
---
# TinyFugue compatibility

WaypointMU's scripting language is **TinyFugue-compatible**: it aims to run TinyFugue 5.0 scripts exactly as TinyFugue does, and it
loads TinyFugue's own standard library unchanged. This page is for people who know TinyFugue: what is the same, what differs on
purpose, and what is not there.

WaypointMU is a separate program, written independently. It is not TinyFugue, it is not made or endorsed by TinyFugue's authors, and
they do not support it. If a script behaves differently here, that is a WaypointMU problem: see [[Reporting a problem]].

## What is the same

* The command syntax, the statement separator `%;`, macros, triggers, hooks, gags and hilites with all their options, priorities and
  fall-through.
* Substitution (`%1`, `%*`, `%{name}`, `%P1`, `$[...]`, `$(...)`), expressions, variables and nearly all the built-in functions.
* Glob, simple and regexp patterns.
* Worlds and world types, `/addworld`, `/connect`, the world file, the `LOGIN` and `CONNECT` hooks.
* TinyFugue's standard library (tf-lib) itself: `stdlib.tf` and the other `.tf` files are TinyFugue's own, so `/alias`, `/tick`,
  `/grep` and the rest behave as they do there. See [[Libraries]].
* Messages, warnings and errors are worded as TinyFugue words them, so scripts that look for them still work.
* `/ver` and the variable `TFVERSION` report the TinyFugue release the language matches (`5.0 beta 8`), which is what version tests in
  scripts compare against.

wpmu keeps TinyFugue's screen: the output window, the status line and the input window, the pager, the key bindings. Before every
release its output is checked against a large set of recorded results.

## Differences on purpose

The language reproduces TinyFugue's results, including its quirks. It differs only where TinyFugue's result is a defect: a wrong
number, damaged text, a crash or a hang.

| you write | TinyFugue | WaypointMU |
|---|---|---|
| `/echo $[1 + 4294967296]` | `1` | `4294967297` |
| `/echo $[100000 * 100000]` | `10000000000.` | `10000000000` |
| `/echo $[tolower("ÀÉÎ")]` | damaged text | `àéî` |
| `/echo $[char(8364)]` | one byte | `€` |
| `strrep("x", 99999999999999999999)` | hangs | a warning, no value |

* **Integers are 64-bit.** Arithmetic does not lose its high bits; a result becomes a real number only when it does not fit in 64
  bits, and `++x` past the largest integer is an error.
* **Text is characters, not bytes.** `tolower()`, `toupper()`, `strlen()`, `substr()` and the rest count and change characters, so
  accented letters and other UTF-8 text are safe. `char(n)` below 256 still gives the single byte `n`.
* **Size limits.** A string may not grow past 16 MiB: `strrep()` and `pad()` warn instead of hanging.
* **No hangs.** A runtime error in a macro from a loaded file is reported and the script continues; `%?` inside a macro called as a
  function does not hang.
* **Converting a huge real to an integer** gives the largest integer instead of a value that depends on the machine.

## Known small differences

These are on the list to be fixed:

* A lone `$` followed by a blank is kept (`[a $ b]`), where TinyFugue drops it. Write `$$` for a dollar sign in both.
* `%{1-}` with an empty default is an ordinary default; TinyFugue also drops the text in front of it.
* A malformed `%{...}` stops a macro at that command; TinyFugue stops it before its first command.
* `getopts()` accepts a numeric option whose value is separated from its letter, and leaves the option unset.
* Regular expressions do not support recursion, subroutine calls and backtracking verbs such as `(*SKIP)`: the pattern is rejected
  with a warning. See [[Patterns]].
* Macro numbers in `/list` differ, because the client defines a different number of library macros at startup.

## The program's own name and files

* `/version` prints the client's own name and version: wpmu or the WaypointMU Client, and the engine version. `/ver` keeps
  TinyFugue's answer (above).
* The variable `version` holds the client's version text; test `TFVERSION` for the language level.
* wpmu's own library files load from its `wpmu/` folder. `/load gtf/...` still finds them, for scripts written for wpmu's earlier
  name, gtf.
* A game asking for your terminal type gets `TINYFUGUE` first, because games recognise TinyFugue by name, then your terminal type,
  then `WPMU`.

## What is not there

* The Python and Lua bridges of some patched TinyFugue builds (`/python`, `/calllua` and the rest) answer "not supported by this
  client". WaypointMU has its own Lua and JavaScript instead. See [[Commands that are not supported]].
* `/reboot` is not supported by the WaypointMU Client. In wpmu it is the same as `/restart`, which replaces the program without dropping
  your connections ([[client]]).
* wpmu always keeps one window per world; TinyFugue's single shared window is not available.
* MCCP version 1 compression; version 2, which games use today, is supported.
* wpmu reads keys as an xterm sends them and does not use your terminal's termcap entry ([[keys]]).
* The WaypointMU Client is a window, not a terminal: it wraps, scrolls and pauses the output itself (scrolling up pauses instead of
  `--More--`), and commands that only make sense in a terminal, such as `/sh`, say they are not available there. Links from MXP and
  Pueblo go to the game as typed text and never run client commands.

## What WaypointMU adds

Lua and JavaScript ([[Lua scripting]], [[JavaScript scripting]]), Mudlet scripts ([[Mudlet compatibility]]), the data channels
GMCP, MSDP and MSSP with functions to read them ([[Protocol functions]]), `/reconnect`, CMCP consoles ([[CMCP console protocol]]),
[[Packages]] and [[Extensions]]. wpmu also has panels, layouts, a remote-access server and `/restart`; see [[client]].

## The manual

This help is WaypointMU's own, written for both clients. TinyFugue's manual is no longer used; where a command behaves as TinyFugue's
does, its page says **TinyFugue-compatible**.

See also: [[The scripting language]], [[Commands that are not supported]], [[Copyright and licence]].
