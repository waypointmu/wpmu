---
title: Tips and style
topics: tips, scripting tips, style
section: Scripting language
order: 280
---
# Tips and style

Habits that keep scripts short, fast and easy to fix, gathered from the ways scripts usually go wrong. None of this is required; all of
it saves time later.

## Organising your files

* **Keep your scripts in files, not only in memory.** Write them in a text editor and `/load` them, rather than typing `/def`s and
  saving with `/save`. A file keeps your comments, your layout and your order.
* **One file per game or per job**, loaded from your startup file. See [[Startup files]].
* **Start a library file with `/loaded`** and load it with `/require`, so loading it twice does no harm:

```
/loaded mystuff.tf
/def -i ms_hello = /echo hello from mystuff
```

* **Or load it with `/load -o`.** `/load -o file` skips a file that was already loaded and returns 1, so the file needs no `/loaded`
  line. `/require -o file` does the same. This is an addition to TinyFugue, which has no `-o`; keep the `/loaded` line in a file that
  must also work there.

* **Comments** are lines starting with `;` or `#`. Long definitions can be split over lines that end with `\`.
* **One startup file for both clients.** wpmu and the WaypointMU Client share `~/.wpmurc`. The variable `wpmu_front` is `tui` in wpmu and
  `gui` in the WaypointMU Client (and unset in TinyFugue), so a block can be kept to one of them:

```
/if (wpmu_front =~ "tui") /visual on%; /endif
```

## Naming

* **Give every trigger and hook a name.** Unnamed macros show up as numbers in messages and lists, and are hard to remove.
* **Use a prefix** for everything in one file (`ms_` for "mystuff"), so names do not collide with tf-lib or with other files.
  `/purge -i ms_*` then removes the whole set (without `-i`, it leaves
  invisible macros alone).
* **Mark helper macros `-i`** (invisible), so they stay out of `%mecho` and plain listings.

## Triggers

* **Make patterns specific.** Every trigger is tested against every line. `{*} tells you: *` costs little; `*` with a condition in the
  body costs on every line.
* **Anchor regexps** with `^` and `$` unless you really want "anywhere in the line".
* **Prefer a glob** when you do not need to capture anything: it is easier to read and ignores case.
* **Use a regexp group** when you need part of the line, instead of counting words with `%3`.
* **Use priorities on purpose.** Observers (logging, counting) at a high priority with `-F`; special cases above general ones; never two
  plain triggers at the same priority on the same text. See [[Priority and fall-through]].
* **Keep `-E` conditions to a variable test.** They are evaluated for every line.
* **Restrict per-game triggers to their world** with `-w` when you play more than one game.
* **Guard against loops**: a trigger that sends a command whose answer matches the same trigger will run until `%max_trig` stops it.

## Bodies

* **Use `/let` for working values**, so they vanish when the macro ends and do not clash with globals. Use `/set` only for things that
  must last.
* **Inside expressions, use the names**, not `%` substitutions: `{P1}`, `{1}`, `total + 1` rather than `%P1`, `%1`, `%total + 1`.
  Substitution happens first and can turn odd text into odd code.

```
/def -mregexp -t'^(\w+) gives you (\d+) gold' ms_gold = \
  /test gold += {P2}%; /echo total %gold
/set gold=0
/trigger Ann gives you 5 gold coins.
/trigger Ann gives you 7 gold coins.
```

```
total 5
total 12
```

* **Defining a macro from a macro**: one `%` is substituted when the outer macro runs, `%%` survives to the inner one. This is how you put
  a variable's value into a trigger pattern:

```
/def ms_watch = \
  /def -t'%{1} arrives*' ms_watch_%{1} = /echo %%{1} is here!
/ms_watch Bob
/trigger Bob arrives from the north.
```

```
Bob is here!
```

* **Return values** with `/return`, and read them with `$[...]` or `%?`. A macro can then be used inside an expression like a function.
* **Parse options with `getopts()`** instead of picking `%1` apart by hand. See [[Option parsing with getopts()]].

## Talking to the game

* **Pace long command lists.** Use `/quote` with a delay, or `-P` to wait for each prompt, instead of a loop of `/send`s that floods the
  game (and may get you disconnected). See [[Timers and processes]].
* **Never put a password in a trigger.** Let the world's login send it (see [[Worlds]]).
* **Be careful with text from other players.** Triggers that run `/eval` on a line, or pass `%*` to a command that does substitution, let
  anyone who can make the game print a line run commands in your client. Use `/send` and `/echo` with the text, not `/eval`.

## Performance

* Prefer fewer, more specific triggers to many general ones.
* `/repeat` timers that run often should do little; a timer that runs every 0.1 seconds forever adds up.
* Glob and substring patterns are cheaper than regexps; anchored regexps that start with fixed text are cheap too.

## When something goes wrong

`/trigger -n`, `%mecho` and `/list` answer most questions. See [[Debugging scripts]].

## See also

[[The scripting language]], [[Macros]], [[Triggers]], [[Substitution]], [[Variables]], [[Debugging scripts]], [[The TinyFugue library]]
