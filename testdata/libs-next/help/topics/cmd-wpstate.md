---
title: /wpstate
topics: /wpstate
section: Commands
order: 100
---
# /wpstate

Read and change `state.json`, the file where both clients remember decisions between sessions: what you answered about each library,
the update settings, and what one client keeps for itself ([[How the clients start]]).

## Usage

```
/wpstate [list]
/wpstate get [-s] <path>
/wpstate set [-s] <path> <value>
/wpstate unset [-s] <path>
```

`<path>` names an entry with dots: `update.lastCheck`, `lib.cairn-gtf.autoUpdate`. Without `-s` it is in this client's own part of the
file; with `-s` in the part both clients share (where the library decisions are).

## Examples

```
/wpstate list
% wpstate_lib_cairn_gtf_decision = installed  [shared]
% wpstate_update_lastcheck = 1764756000  [tui]
% /Users/me/.wpmu/state.json
/wpstate set -s libDefaults.autoUpdate off
/wpstate set reminded yes
```

## Details

* Each entry is also a variable, `wpstate_` and the path in lower case with other characters turned into `_`: `lib.cairn-gtf.autoUpdate`
  is `%wpstate_lib_cairn_gtf_autoupdate`.
* `/wpstate set` writes the file and the variable. A plain `/set` of the variable is for this session only and is not written, so your
  startup file can override a recorded value each time.
* A value made of digits is stored as a number.
* When the other client changes the file, the variables follow within a second.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/lib]], [[How the clients start]]
