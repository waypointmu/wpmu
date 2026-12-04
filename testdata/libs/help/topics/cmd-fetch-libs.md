---
title: /fetch_libs
topics: /fetch_libs
section: Commands
order: 100
---
# /fetch_libs

Download the script libraries the WaypointMU Client needs and has not got yet, and start using them at once. This command is in the WaypointMU Client; wpmu does the same from the command line with `wpmu --fetch-libs`.

## Usage

```
/fetch_libs
```

## Examples

```
/fetch_libs
% Looking for missing libraries in the WaypointMU registry...
% Installed tf-lib 5.0.8 (GPL-3.0-or-later) in /Users/me/.wpmu/libs/...
```

When everything is there:

```
/fetch_libs
% Looking for missing libraries in the WaypointMU registry...
% Every library is installed.
```

## Details

* The libraries are the TinyFugue library (tf-lib), Mudlet's Lua library (mudlet-lua), and the CMCP extension and the widget toolkit it uses. Each is a signed release listed in the WaypointMU registry, checked before it is installed. See [[Libraries]].
* They go into `libs` in your data folder (`~/.wpmu/libs`), shared with wpmu: a library either program downloaded serves both.
* The download runs in the background; the client stays usable. When it is done, a newly installed TinyFugue library is loaded straight away, and CMCP starts in worlds that use it.
* Running `/fetch_libs` also forgets an earlier "Not now" at the first-run library question. The same download is offered from the Tools menu (Libraries).
* In wpmu, quit and run `wpmu --fetch-libs` in a shell (add `--yes` to skip the question); `wpmu --libs` lists what is installed.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[Libraries]], [[Troubleshooting]], [[install]]
