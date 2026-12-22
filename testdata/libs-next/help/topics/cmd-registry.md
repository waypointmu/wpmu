---
title: /registry
topics: /registry, registry verify
section: Commands
order: 100
only: tui
---
# /registry

Check that wpmu's list of connections agrees with the world database and with everything kept for each world. It only reads: it changes nothing.

## Usage

```
/registry verify
```

## Examples

```
/registry verify
```

```
% registry ok
```

When something disagrees, each problem is a line starting with `% registry:`, for example that a session holds a different world id than the database has, or that a window belongs to the wrong session. Returns 1 when all is well and 0 otherwise.

## Details

* Type it yourself. A trigger, a hook or a script is refused.
* Any other word after `/registry`, or none, prints the usage line and returns 0.
* [[/relay]] `doctor` runs the same check and says `registry ok` or how many problems there are.
* If it reports problems, copy the lines into a [[Reporting a problem]] report.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/relay]], [[/listsockets]], [[Troubleshooting]]
