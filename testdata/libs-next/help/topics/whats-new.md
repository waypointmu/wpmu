---
title: What's new
topics: news, whats-new, what's new, changes
section: Start here
order: 12
---
# What's new

The latest changes to the clients and to this help. [[client]] describes the client you are using.

## 0.5.0: a new scripting engine

* Scripts now run on a new engine, gtfparser2, with its standard library built into the program ([[The script library]]).
  TinyFugue scripts are meant to run unchanged. tf-lib and cairn-tf are no longer downloaded or loaded; WaypointMU's own library is
  now cairn-gtf.
* **The default keys are modern** ([[keys]]); `/require kb-tf.tf` gives TinyFugue's. Completion is off until `/completions on`.
* New for scripts: [[Lists, maps and containers]], [[/try]], [[/async and /await]], [[/on and /emit]], [[/foreach]], [[/ref]],
  [[Script security]] (jails and ranks), and breakpoints for TF macros in the Developer Tools.
* Gone: `/rwho`, `/finger`, `/spell_line`, `/signal`, saved histories by script.
* **Upgrading a script that loads old tf-lib files.** These have no replacement: `changes.tf`, `color.tf`, `cylon.tf`,
  `factoral.tf`, `finger.tf`, `hanoi.tf`, `kb-old.tf`, `kb-os2.tf`, `kb_badterm.tf`, `kbstack.tf`, `local-eg.tf`, `rwho.tf`,
  `self.tf`, `spc-page.tf`, `spell.tf`, `testcolor.tf`. Remove the lines that load them (`color.tf` alone still loads
  without a word: the engine has the colours). wpmu also says so when a script asks for one. `psh.tf` is gone too, but
  `/psh` itself is now always there: remove the `/require psh.tf`.
* The start-up hook is `GTF_BOOT_DONE` and the variable `gtf_front`; the earlier `WPMU_BOOT_DONE` and `wpmu_front` still work.

## The help

<!-- tui -->
* The help is now a package of its own, `help`, installed and updated like the other libraries (see [[Libraries]]). A client without
  it says so and tells you to run `/lib install help`.
* `/help` is a short contents page. Long topics are split into pages (`/help def`, `/help def2`...), each fitting one screen, and
  `/help commands`, `/help topics` and `/help entries` are indexes. When a help page is taller than the window, wpmu pauses with
  "(press space to continue or esc to cancel)".
<!-- gui -->
* The help is now a package of its own, `help`, installed and updated like the other libraries (see [[Libraries]]). A client without
  it says so and tells you to run `/lib install help`.
<!-- end -->

<!-- tui -->
## wpmu 0.1.0-beta2 to beta4

* **Copying in tmux** works again. With tmux's `mouse` off, wpmu leaves the mouse alone over the game's text, so a plain drag and
  Cmd+C work as in your other tmux windows; with it on, wpmu takes the mouse, the wheel scrolls its history and a copy goes
  through tmux to your terminal's clipboard. See [[Mouse, copying and tmux]].
* **World forms.** `/addworld` alone opens a form for a new world and `/listworlds -g` the world manager; both can save to your
  world file. See [[The world form and manager]].
* **Paged help.** `/help` alone shows the contents page, and long topics are split into pages that fit the screen (above).
* **MXP across /restart.** MXP and Pueblo stay on across [[/restart]] and `/update -r`, so a game's links, colours and entities
  such as `&lt;` are still decoded afterwards instead of shown as text.
<!-- gui -->
## Worlds

* `/addworld` with no arguments opens the World manager on a new world, and `/listworlds -g` opens the World manager. Both work
  in a tab attached from a relay too. When TinyFugue's `WORLDFILE` names a file other than the client's `worlds.tf`, the World
  manager offers **Save to** that file. See [[/addworld]].
<!-- end -->

## Scripting

* Three languages on one engine: the [[TinyFugue-compatible language|The scripting language]], [[Lua|Lua scripting]] and
  [[JavaScript|JavaScript scripting]].
* [[Packages]] add features, settings and commands; a package can be installed for every world or for one.

See also: [[Welcome to WaypointMU]], [[Libraries]].
