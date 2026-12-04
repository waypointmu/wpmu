---
title: /quit
topics: /quit
section: Commands
order: 100
---
# /quit

Leave WaypointMU: close every connection and end the program.

## Usage

```
/quit
```

## Examples

```
/quit
```

A key that quits:

```
/bind ^X^C = /quit
```

## Details

* `/quit` does not ask for confirmation, even with worlds connected. Any options (such as `-y`, which some TinyFugue scripts pass) are accepted and ignored.
* The program ends after the command that ran `/quit` finishes, so the rest of a macro body still runs.
* Connections are closed without a goodbye to the game; send the game's own `quit` first if it should save your character.
* In the WaypointMU Client, `/quit` closes the application, like choosing Quit from the menu.
* In wpmu, `/restart` restarts the program in place and keeps your connections (see [[client]]).

## Compatibility

TinyFugue-compatible in effect. WaypointMU never asks "Really quit?" before quitting.

## See also

[[/dc]], [[/suspend]], [[/core and /reboot]]
