---
title: /script and /unload
topics: /script, /unload
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /script and /unload

See the script files that are loaded, and switch off or remove what one of them made.

## Usage

```
/script [list]
/script info|stop|resume|unload|reload|safe|budget name
/unload file
```

## Example

```
/script list
/unload ~/combat.tf
```

## Details

* Each loaded file is a script. `list` shows each with its rank, its state, and how many macros, triggers, timers and errors it has.
* `stop` and `resume` switch one off and on, `unload` removes it, `reload` loads it again, `budget` limits what it may use.
* `/unload file` removes what the file created: macros, triggers, hooks, keys and timers.
* The name is the file's full path as `/script list` shows it.

## Compatibility

Not in TinyFugue. `/scripts` is a different command, for Lua and JavaScript ([[/scripts]]).

## See also

[[/load and related]], [[/profile]], [[Script security]]
