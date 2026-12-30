---
title: /grant and /export
topics: /grant
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /grant and /export

Give a jailed script a right, or let it show one name to the outside.

## Usage

```
/grant [-d] [-w<world>] script permission...
/export name
```

## Details

* `/grant` gives a permission to a script loaded with `/load -jail`; `-d` takes it back.
* Inside a jail, `/export name` makes a macro visible outside it.
* Typed by you, `/export name` marks a variable for shell commands, as in TinyFugue.

## Compatibility

`/grant` is not in TinyFugue.

## See also

[[Script security]], [[/lane, /allow and /deny]], [[/load and related]]
