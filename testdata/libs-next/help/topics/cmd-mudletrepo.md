---
title: /mudletrepo
topics: /mudletrepo
section: Commands
order: 100
---
# /mudletrepo

Browse and install from Mudlet's public package repository, the same list Mudlet's own package manager shows. Today this command is in wpmu.

## Usage

```
/mudletrepo [list]
/mudletrepo search words
/mudletrepo info name
/mudletrepo install name
/mudletrepo refresh
```

## Subcommands

| Subcommand | Does |
|---|---|
| `list` (or nothing) | Every package in the repository, by name, with its version and title. |
| `search words` | Packages whose name, title, author or description match. `/mudletrepo words` (any words that are not a subcommand) searches too. Also `find`. |
| `info name` | The package's author, title and description, its page on packages.mudlet.org and the file it downloads. |
| `install name` | Install it in the current world, as `/package install` does. |
| `refresh` | Fetch the repository's list again. |

## Examples

```
/mudletrepo search map
/mudletrepo info generic_mapper
/mudletrepo install generic_mapper
/package yes
```

## Details

* Like `/package`, it works on the current world: run it in a world's window.
* The list is kept for each world for a day; `refresh` fetches it at once. When you are offline the kept copy is used.
* The repository is run by Mudlet's community, not checked by WaypointMU, and its packages are unsigned: every listing says so, and every install asks you first.
* Installed packages need Mudlet mode in that world (`/worldset world lua_mode=mudlet`).

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/package]], [[Packages]], [[Mudlet compatibility]]
