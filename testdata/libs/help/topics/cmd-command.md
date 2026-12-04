---
title: /command
topics: /command, /commands, addon commands
section: Commands
order: 100
---
# /command

Lists, runs and removes the addon commands your scripts and packages added to the command palette
(Mudlet's `addCommand` and the same in every language), and answers a package that asks to add
some.

## Usage

```
/commands [text]
/command <number or name>
/command remove <number>
/command allow <package>
/command deny <package>
```

## Examples

```
/commands
%   1  Speech > Talk  [Ctrl+Alt+S]  from package mudlet-tts
/command talk
/command remove 1
```

## Details

* `/commands` lists every command of the current world with its number, where it sits in the menu,
  its shortcut, whether it is off or checked, and who added it. With text it lists the commands
  whose name or menu path contains it.
* `/command` with a number or a name runs that command, as clicking it in the WaypointMU Client's
  toolbar or palette does. A name must match one command only.
* `/command remove` removes any command, whoever added it. A package's commands also go when the
  package is disabled or uninstalled.
* Who may add commands is a setting per scope, each `allow`, `ask` or `deny`:
  `commands_user` (your own scripts, default allow), `commands_installed` (packages you installed,
  default ask) and `commands_world` (packages a world or game delivered, default ask). Use
  `/set commands_installed=deny` for every world or `/worldset <world> commands_world=allow` for
  one. When a package asks, its commands wait, hidden, until you answer with `/command allow` or
  `/command deny` (the answer lasts for the session).
* The WaypointMU Client shows the same commands and settings (Preferences > Scripting).
