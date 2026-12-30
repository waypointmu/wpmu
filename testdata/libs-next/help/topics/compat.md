---
title: TinyFugue compatibility
topics: tinyfugue, tf, compat, compatibility, differences, tf-compat, tf-differences
section: Reference
order: 40
---
# TinyFugue compatibility

WaypointMU's scripting language is **TinyFugue-compatible**: existing TinyFugue scripts are meant to run unchanged. It is run by
gtfparser2, with its own standard library. This page is for people who know TinyFugue: what is the same, what differs on purpose,
and what is not there.

WaypointMU is a fully compatible TinyFugue-style client: its interface and its scripting feel like TinyFugue's, so players who know TinyFugue feel at home, with modern features added. It is written independently and is not made or endorsed by TinyFugue's authors. If a script behaves differently here, that is a WaypointMU problem: see [[Reporting a problem]].

## What is the same

* The command syntax, the statement separator `%;`, macros, triggers, hooks, gags and hilites with all their options, priorities and
  fall-through.
* Substitution (`%1`, `%*`, `%{name}`, `%P1`, `$[...]`, `$(...)`), expressions, variables and nearly all the built-in functions.
* Glob, simple and regexp patterns.
* Worlds and world types, `/addworld`, `/connect`, the world file, the `LOGIN` and `CONNECT` hooks.
* The standard library: `/alias`, `/tick`, `/grep`, the world shortcuts and the rest behave as they do there. See
  [[The script library]].
* Messages, warnings and errors are worded as TinyFugue words them, so scripts that look for them still work.

wpmu keeps TinyFugue's screen: the output window, the status line, the input window and the pager.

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

## The library and the keys

* **The default keys are modern** ([[keys]]). `/require kb-tf.tf` gives TinyFugue's, `kb-emacs.tf` and `kb-bash.tf` others.
* **Completion is off** until `/completions on`.
* **Not included, with no replacement:** `changes.tf`, `color.tf`, `cylon.tf`, `factoral.tf`, `finger.tf`, `hanoi.tf`,
  `kb-old.tf`, `kb-os2.tf`, `kb_badterm.tf`, `kbstack.tf`, `local-eg.tf`, `rwho.tf`, `self.tf`, `spc-page.tf`, `spell.tf`
  and `testcolor.tf`; `/signal`, `/xtitle` and `/shl`. Loading one of those files reports "No such file or directory".
* `psh.tf` is gone but `/psh` is always there. `savehist.tf` only says it was removed, since keeping history is the client's
  job.
* **Small changes:** `/not` with nothing does nothing, `/purgeworld` takes several patterns, `/watch` matches whole names,
  `/randline` picks a random line, `/at` reads a two-digit year as 20xx, and `textencode` handles any alphabet.
* **Globs ignore letter case in every alphabet.**
* `/load -o` loads a file once; a file of yours with a library file's name, found first, replaces it.
* Macro numbers in `/list` differ, and messages for bad regular expressions differ.

## Additions

Lists, maps and other containers ([[Lists, maps and containers]]), `/try` and `/throw`, `/await` and `/async`, `/on` and `/emit`,
`/foreach`, `/ref`, `/ondone`, lanes and jails ([[Script security]]), calls to and from Lua and JavaScript, `.gtfx` script packages
and a debugger in the Developer Tools.

## The program's own name and files

* `/version` prints the client's own name and version, wpmu or the WaypointMU Client, and the engine, never a TinyFugue release.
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
[[Packages]] and [[Extensions]]. wpmu also has panels, layouts, a remote-access server and `/restart`; see [[client]].

## The manual

This help is WaypointMU's own, written for both clients. TinyFugue's manual is no longer used; where a command behaves as TinyFugue's
does, its page says **TinyFugue-compatible**.

See also: [[The scripting language]], [[Commands that are not supported]], [[Copyright and licence]].
