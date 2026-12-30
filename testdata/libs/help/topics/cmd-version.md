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
% WaypointMU version 0.5.0 (wpmu).
% Copyright (C) 2026 Rick Bird.
% Engine: waypointmu v..., gtfparser2-1.0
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

* `/version` prints the program's name and version, a copyright line and the engine it runs. The WaypointMU Client prints its own
  name and version in the same form.
* `%version` holds the first line without the `% ` and the final full stop.
* `/ver` returns (as its result, not printed) the engine's version, the value of `%TFVERSION`. It is **not** a TinyFugue release
  number, so a script that compares it with `5.0` will not do what it did in TinyFugue.
* `/vercmp` (also from the library) compares two versions written the TinyFugue way, `major.minor level revision`, where the level is `alpha`, `beta`, `gamma` or `stable`. It returns a negative number when the first is older, 0 when they are equal and a positive number when it is newer (only the sign matters). A version in any other form prints `Bad version format` and returns -2, so it cannot compare WaypointMU's own version numbers.
* To check which client a script runs in, test `%gtf_front` rather than the version text: it is `tui` in wpmu and `gui` in the WaypointMU Client.

## Compatibility

The commands are TinyFugue's; the text is WaypointMU's. Scripts that look for "TinyFugue" or a TinyFugue version number in `%version` or `/ver` need changing.

## See also

[[/features]], [[Special variables]], [[TinyFugue compatibility]], [[Copyright and licence]]
