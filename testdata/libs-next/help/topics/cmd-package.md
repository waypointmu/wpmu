---
title: /package
topics: /package, /pkg
section: Commands
order: 100
---
# /package

Install packages into your package library and choose where they run: in one world, in several, or client-wide. Mudlet packages and WaypointMU's own signed packages both work.

## Usage

```
/package [list] [-w world | -g | -l]
/package [-w world] -e|-d name
/package -g -e|-d name
/package -g -x|-i world name
/package install name|file|url [-w world | -g | -n]
/package link folder|file [-w world | -g]
/package info name
/package order name n|first|last|before p|after p
/package update [name]
/package pin name [version|off]
/package rollback name
/package suspend|resume name
/package uninstall name [-k] [here|everywhere]
/package scope name [global|world] [-w world]
/package autoadd name [off|all|types] [-x|-i world]
/package needs name [-w world] [module=impl|mudlet|wpmu|isolate|reset]
/package grants [name]
/package grant|revoke name capability
/package settings name [-w world | -g] [key [value] | key=value ...]
/package settings name [-w world | -g] reset [key]
/package enable|disable|reload name
/package yes|no|here|everywhere
```

`/pkg` is another name for `/package`.

## Where packages run

A package is installed once into your **library** and runs where you **activate** it. `-w world` picks a world (the world you typed in when you leave it out); `-g` means client-wide, for every world at once. Each world keeps its own copy of a package's data.

## Options and subcommands

| Option or subcommand | Does |
|---|---|
| `list` (or nothing) | The world's packages in load order with their state, and the client-wide packages acting there. `-l` lists your whole library, `-g` what runs client-wide. With no world in front it lists the library. |
| `-e`, `-d` | Activate a package in a world, or deactivate it (its data there is kept). A Mudlet package is shown with its warning first; one that another world's game sent you is marked so. |
| `-g -e`, `-g -d` | Run a package client-wide, or stop it. Running one client-wide asks first, once: it can see and act in every world. |
| `-g -x`, `-g -i` | Keep one world out of a client-wide package, or let it back in. |
| `install` | Install a package and activate it in the world. `-n` only adds it to the library; `-g` adds it and runs it client-wide. A name is looked up in the WaypointMU registry first, then Mudlet's repository. Also `add`. |
| `link` | Run a package from your own folder, as Mudlet runs a module; `reload` picks up your edits. |
| `info` | Scope, versions, where it is active, its rule, pin and needs; then what it is and what it runs in the world. |
| `order` | Move a package in the world's load order. It applies when the world's scripts load next. |
| `update` | Install newer versions; one package or every package of the world. Also `upgrade`. |
| `pin`, `rollback` | Keep a package at a version (`off` lets it update again), or go back to the version installed before, when your library still has it. |
| `suspend`, `resume` | Switch a package off everywhere without forgetting where it was active, and back on. |
| `uninstall` | Take a package out of the world. If other worlds also run it you are asked: `here` (this world only) or `everywhere` (every world and your library; `-k` keeps each world's data). Also `remove`, `rm`. |
| `scope` | Show or change whether a package runs in worlds or client-wide. Changing it moves the package: `global` asks the client-level question, stops it in its worlds (their data is kept) and runs it client-wide; `world` ends its client-wide run and, with `-w`, adds it to that world. A package that runs in a world can never see, hear or send to another world. |
| `autoadd` | A rule that adds the package to worlds for you: `all`, or game types such as `mush` or `pennmush,cobramush`. `-x world` keeps a world out of the rule, `-i` lets it back in. `off` removes the rule. |
| `needs` | Show or change which library modules the package uses: `Geyser=mudlet`, `mudlet` (Mudlet's own library for everything), `wpmu` (WaypointMU's own libraries for everything; a Mudlet package asks which when it is installed, see [[Libraries]]), `isolate`, or `reset`. `-w` changes one world only. |
| `grants`, `grant`, `revoke` | List, give or take back a package's access to a folder outside its own (`fs:read:` or `fs:write:`). |
| `settings` | A WaypointMU package's own settings, as it declares them: with no more words, each setting with its value, type and range; `key` shows one value, `key value` (or `key=value`, several at once) changes it, `reset` puts one or all back to the default. A world package's settings belong to the world (`-w` picks another); a client-wide package's to the whole client, except any it keeps per world. A secret (an API token, say) is never shown, only whether it is set. Mudlet packages keep their settings themselves. |
| `enable`, `disable`, `reload` | The older spellings of `-e` and `-d`, and running a package again from its files. |
| `yes`, `no`, `here`, `everywhere` | Answer the question a command is waiting on. |

## Examples

```
/package install echo
/package yes
/package -w Nexus -e echo
/package autoadd echo mush
/package -g -x Dune notes
/package settings generic-map room_size 5
/package uninstall echo
/package here
```

Names with spaces go in quotes: `/package info "My Gui"`.

## Package names

Lists show each package by its short name, the last part of its id: `help` for `c/waypointmu/help`. `/package info` shows the whole id, and so does a list when two packages in it share a short name. Any command takes the short name or the whole id; when a short name fits more than one package you are asked for the whole id.

Lists fit the width of the window: where there is no room, long entries are shortened and the less important columns left out, so make the window wider, or use `/package info`, to see everything.

## Details

* Worlds attached from a relay are no different: `/package` there installs on this computer and runs the package here. Packages that run on the relay itself are managed on the relay.
* Mudlet packages carry no signature. Before one is installed or added to a world you are told so and shown where it came from; nothing happens until you answer `/package yes`. A newer question replaces an unanswered one.
* WaypointMU packages are installed only when the registry's signed list names that exact release.
* A package's scripts may read and write only its own folder unless you grant more.
* A panel's title names the package it came from only when nothing vouches for that package: it is not official, not signed by WaypointMU and not signed by the game that sent it. In wpmu `/set panel_package_names=always` or `never` changes that (unset is the default). In the WaypointMU Client it is **Preferences > Display > Panel titles > Package name on panel titles**: **Unverified packages only** (the default), **Always** or **Never**.
* Mudlet packages run in Mudlet mode; a world switches to it when you add one, unless you chose native Lua for that world.
* Package settings are checked against what the package declares: a number outside its range, a word that is not one of its choices or a colour that is not `#rrggbb` is refused. They are kept with the world's data, so they go when the package's data in that world goes (uninstalling it there; `everywhere -k` keeps them).
* In wpmu, typing or pasting the path of a package file on the input line offers to install it.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[Packages]], [[/mudletrepo]], [[Mudlet compatibility]], [[/extensions]], [[Security and permissions]]
