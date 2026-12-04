---
title: /listvar
topics: /listvar
section: Commands
order: 100
---
# /listvar

Lists global variables whose names match a pattern, sorted by name. With no pattern it lists every global variable, including the
client's special ones.

## Usage

```
/listvar [-s] [pattern]
```

## Options

| Option | Meaning |
|---|---|
| `-s` | short form: names only |

## Examples

```
/set my_hp=40
/set my_mp=12
/listvar my_*
/listvar -s my_*
/listvar {my_hp|wrap}
```

```
/set my_hp=40
/set my_mp=12
my_hp
my_mp
/set my_hp=40
/set wrap=on
```

## Details

* The pattern is a glob: `*` matches anything, `?` one character, `{a|b}` either word. Everything after the options is one pattern.
* The full form is a `/set` command for each variable, so the output can be pasted into a script file.
* Only global variables are listed; locals made with `/let` are not.
* The return value is the number of variables listed.
* To test for one variable in a script, `isvar("name")` is simpler; see [[/ismacro and /isvar]].

## Compatibility

Partly TinyFugue-compatible. TinyFugue's `/listvar` also accepts `-m` (pattern style), `-g` (globals that are not exported), `-x` (only
exported ones), `-v` (values only) and a second pattern for the value. WaypointMU accepts these options but does not act on them: it
always matches the name with a glob, and a second pattern becomes part of the name pattern.

## See also

[[/set and /unset]], [[Variables]], [[Special variables]], [[/ismacro and /isvar]]
