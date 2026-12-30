---
title: /paths
topics: /paths, wpmu --paths
section: Commands
order: 100
since: wpmu 0.3.0
---
# /paths

Shows where the client looks for its startup files, its script libraries and its help, and what it found in each place.

## Usage

```
/paths
```

## Details

* The listing has your data folder, the startup files in the order they run (a later one changes what an earlier one set), the program's own scripts, and each library with the folders searched and the version used. Each place is marked `present`, `absent` or `no such folder`.
* Use it when a script or library does not load, or to see which copy of a file wins. To change one library file, see [[/override]].
<!-- tui -->
* From a shell, `wpmu --paths` prints the same listing.
<!-- end -->

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/override]], [[/lib]], [[Libraries]], [[Startup files]]
