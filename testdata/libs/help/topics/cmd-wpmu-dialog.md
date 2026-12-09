---
title: /wpmu_dialog
topics: /wpmu_dialog, wpmu_dialog(), wpmu_typed(), wpmu_dialogs, cairn-worlds.tf
section: Commands
order: 100
---
# /wpmu_dialog

Opens one of the client's own windows by name. cairn-tf's `/addworld` and `/listworlds` use it to open the world form and the
world manager; your own macros can too.

## Usage

```
/wpmu_dialog name [args]
wpmu_dialog(name [, args])
wpmu_typed()
```

| name | opens |
|---|---|
| `worlds` | the world manager: wpmu's over the output, the WaypointMU Client's World manager (what [[/listworlds]] `-g` opens) |
| `worlds-add` | wpmu's form for a new world, the Client's World manager on a new world (what [[/addworld]] alone opens) |

The variable `wpmu_dialogs` lists the names this client knows. A name it does not know prints a message and returns 0.

## Details

* `/wpmu_dialog` and `wpmu_dialog()` return 1 when the window opened and 0 when it could not: in wpmu without visual mode (the
  new-world form then says nothing, so a macro can go on and do something else) or in a window too small for it.
* `wpmu_typed()` is 1 inside a macro that a line you typed ran directly, and 0 when a script ran it: another macro, a trigger, a hook,
  a key binding, a timer, or `$(...)`. It is how a macro can open a window for you at the prompt and keep TinyFugue's behaviour for
  scripts:

```
/def -i addworld = \
    /if ( {#} == 0 & wpmu_typed() & wpmu_dialog("worlds-add") ) \
        /return 1%; \
    /endif%; \
    /@addworld %*
```

* That is cairn-tf's own `/addworld` (`cairn-worlds.tf`, loaded after tf-lib and before your startup files). A `/def addworld` of
  your own in a startup file replaces it; `/@addworld` always runs the built-in command.

## Compatibility

Not TinyFugue commands: WaypointMU additions.

## See also

[[/addworld]], [[/listworlds]], [[How the clients start]]
