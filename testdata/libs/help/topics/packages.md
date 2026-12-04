---
title: Packages
topics: packages, package manager, wpk
section: Lua and JavaScript
order: 70
---
# Packages

A **package** is a bundle of scripts someone else wrote for a game: a combat system, a status window, a mapper's helpers. You install it into one world, and it runs there every time you connect. Packages are installed, switched on and off, updated and removed with `/package`.

Packages are a wpmu feature for now. The WaypointMU Client has a Packages tab in Preferences, but it cannot install packages yet.

## Two kinds

| kind | files | runs in |
|---|---|---|
| Mudlet packages | `.mpackage`, `.zip`, `.xml` | a world in Mudlet mode |
| WaypointMU packages | `.wpk` | any world (Lua packages so far) |

**Mudlet packages** are the packages Mudlet users share, read the way Mudlet reads them: their triggers, aliases, timers, keys, scripts and variables. They need the world to be in Mudlet mode (`/worldset mymud lua_mode=mudlet`, see [[Mudlet compatibility]]); in another world the package is installed but waits, and wpmu says how to turn the mode on.

**WaypointMU packages** come from the WaypointMU package registry, a signed list of packages and where they are published. A `.wpk` is installed only when the registry vouches for that exact release: its checksum and its publisher's signature must match.

## Installing

```
/package install generic_mapper
/package install ~/Downloads/healthbar.mpackage
/package install https://example.org/pkgs/ui.mpackage
```

Run it in the window of the world you want the package in: packages belong to one world. A name that is not a file is looked up in the WaypointMU registry, then in Mudlet's public repository; [[/mudletrepo]] lets you browse that repository first. You can also paste or drop a package file's path on the input line: wpmu offers to install it in the world in front.

**Mudlet packages carry no signature.** Nobody has checked who made one or what it does, so wpmu shows what the package contains and asks before installing it. Answer with `/package yes` or `/package no`. A package can send commands to the game and run Lua in its world, so install only packages from places you trust.

A package is copied into the world's folder: Mudlet packages to `~/.wpmu/mudlet/<world>/packages/<name>`, WaypointMU packages to `~/.wpmu/packages/<world>/wpk/<id>`. If you install a newer version and it does not load, the version you had is put back.

## Managing

```
/package                     list this world's packages
/package info healthbar      version, source, checksum, grants
/package disable healthbar   stop it, keep it installed
/package enable healthbar
/package reload healthbar
/package update              update every package of the world
/package uninstall healthbar
```

Disabling a package removes everything it made: its triggers, aliases, timers, keys, event handlers and windows. Updating checks where the package came from: the registry or Mudlet's repository for a newer version, a file or a web address for changed contents.

## Working on a package

`/package link <folder>` runs a package straight from a folder (or a `.xml` file), the way Mudlet runs a module: nothing is copied, and `/package reload <name>` reads your edits.

## What a package may touch

A package runs inside its world's sandbox (see [[Security and permissions]]). A Mudlet package sees only its own folder, `/profile/<name>`, inside the world's Mudlet home. To let it read or write another folder there, grant it:

```
/package grant mapper fs:read:/profile/maps
/package revoke mapper fs:read:/profile/maps
```

## Packages a game offers

A game can offer its own Mudlet package when you connect (Mudlet calls this `Client.GUI`). The setting `mudlet_push` decides what happens:

| value | what happens |
|---|---|
| `never` (the default) | the offer is ignored; wpmu says once that the game has one |
| `ask` | wpmu asks before each new package or version |
| `automatic` | installed without asking, with all the usual checks |

`/set mudlet_push=ask` sets it for every world, `/worldset mymud mudlet_push=ask` for one. An offer must be an https address. The same version is not installed twice.

## See also

[[/package]], [[/mudletrepo]], [[Mudlet compatibility]], [[Extensions]], [[Security and permissions]].
