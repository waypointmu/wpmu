---
title: Internal commands
topics: internal commands, /loadcall, /tfe_capture, /~yield_to_host
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# Internal commands

Commands WaypointMU and its script library use for themselves. You do not need to type them.

## Commands

* `/loadcall file` is the whole body of a macro made by `/autoload`: the first use loads the file, then runs the command it defines. Typed by itself it only reports an error.
* `/tfe_capture` receives the lines of a listing command so the program can read them without showing or recording them.
* `/~yield_to_host name...` lets a library's macros stand aside for commands of the same name that the program itself provides.

## Compatibility

Not TinyFugue commands: WaypointMU additions.

## See also

[[/load]], [[/quote]]
