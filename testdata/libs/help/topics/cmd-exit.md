---
title: /exit
topics: /exit
section: Commands
order: 100
---
# /exit

Stops loading a script file part-way. A file can use it to skip the rest of itself, for example when what it sets up already exists.
It does **not** leave the client; that is [[/quit]].

## Usage

```
/exit [count]
```

## Examples

A file `stop.tf`:

```
/echo before the exit
/exit
/echo never shown
```

```
/load -q stop.tf
/echo back at the prompt
```

```
before the exit
back at the prompt
```

A file that sets things up only when they are missing:

```
/if (ismacro("my_tools_loaded")) /exit%; /endif
/def -i my_tools_loaded = /:
/echo loading my tools...
```

## Details

* `/exit` ends the file being loaded. If the file was loaded by another file, that outer file carries on with its next line.
* Run from a macro, `/exit` ends the macro and every macro that called it; if they were started by a file being loaded, that load ends
  too.
* Typed at the prompt, or in a macro run outside any load, it simply ends the macro.
* `/require` and `/loaded` use the same mechanism to skip files that have been loaded before; see [[/load and related]].

## Compatibility

TinyFugue-compatible, except for the count: TinyFugue's `/exit 2` abandons two nested loads at once. WaypointMU accepts the number but
always abandons only the innermost file.

## See also

[[/load and related]], [[/return and /result]], [[/break]], [[/quit]]
