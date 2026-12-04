---
title: /version and /ver
topics: /version, /ver, /vercmp
section: Commands
order: 100
---
# /version and /ver

Find out which version of WaypointMU you are running, from the command line or from a script.

## Usage

```
/version
/ver
/vercmp version1 version2
```

## Examples

In wpmu:

```
/version
% WaypointMU version 0.0.3 (wpmu), compatible with TinyFugue 5.0 beta 8.
% Copyright (C) 2026 ...
% Scripting engine: gtfparser v0.4.2.
```

The same text is in the variable `%version`, so a script can test it:

```
/if (version =/ "*wpmu*") /echo Running in the terminal.%; /endif
```

Compare two TinyFugue-style version numbers (use the function form, so each version stays one argument):

```
/test echo(vercmp("5.0 beta 8", "5.0 stable 1"))
-17
/test echo(vercmp("5.1 alpha 1", "5.0 stable 1"))
1
```

## Details

* `/version` prints the program's name and version, then a copyright line. wpmu also names the version of its scripting engine on a third line. The WaypointMU Client prints its name and version in the same form, for example `% WaypointMU Client version 0.2.0, compatible with TinyFugue 5.0 beta 8.`, then the copyright line.
* `%version` holds the first line without the `% ` and the final full stop.
* `/ver` returns (as its result, not printed) the TinyFugue release the language is compatible with, `5.0 beta 8` (the value of
  `%TFVERSION`), in both clients, so that scripts can give it to `/vercmp`. TinyFugue's library cuts it out of `/version`'s text,
  which only real TinyFugue prints; both clients replace that `/ver`.
* `/vercmp` (also from the library) compares two versions written the TinyFugue way, `major.minor level revision`, where the level is `alpha`, `beta`, `gamma` or `stable`. It returns a negative number when the first is older, 0 when they are equal and a positive number when it is newer (only the sign matters). A version in any other form prints `Bad version format` and returns -2, so it cannot compare WaypointMU's own version numbers.
* To check which client a script runs in, test `%wpmu_front` rather than the version text: it is `tui` in wpmu and `gui` in the WaypointMU Client.

## Compatibility

The commands are TinyFugue's; the text is WaypointMU's. Scripts that look for "TinyFugue" in `%version` may need changing: the line names WaypointMU and the TinyFugue release it is compatible with.

## See also

[[/features]], [[Special variables]], [[TinyFugue compatibility]], [[Copyright and licence]]
