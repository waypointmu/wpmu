---
title: /lib
topics: /lib, lib_needs(), lib_missing(), lib_state(), lib_dir(), lib_version(), lib_decision(), lib_autoupdate(), lib_check_due()
section: Commands
order: 100
---
# /lib

See the libraries the client uses, install and update them, and change what is remembered about them. The start-up uses the same
command to check the libraries and ask about them ([[How the clients start]]).

## Usage

```
/lib [list|status]
/lib offer [-c<macro>] <id>...|missing
/lib install [-c<macro>] <id>...|missing
/lib check [-f] [-c<macro>]
/lib update [-a] [-c<macro>] [<id>...]
/lib decide <id> installed|declined|ask
/lib autoupdate [<id>] ask|on|off
```

## Subcommands

| subcommand | what it does |
|---|---|
| `list`, `status` (or nothing) | each library: the versions this client works with, the installed version, what was decided, the update setting, and its folder |
| `offer` | shows what would be downloaded (version, size, licence, address) and asks once. Yes installs; no is remembered |
| `install` | downloads and installs without asking: typing it is your consent |
| `check` | asks the WaypointMU registry whether newer versions are out, at most once a day unless `-f`. Offline it stays quiet and tries again at the next start |
| `update` | installs the newer versions, of every library or the ones named. `-a` asks first, and a no skips that version |
| `decide` | records a decision by hand; `ask` forgets an earlier no |
| `autoupdate` | what to do when an update is out: `ask`, `on` (install it) or `off` (do nothing). Without an id it sets the default |

`missing` means every library that is missing and was not declined. With `-c<macro>`, the macro runs when the work is done: `offer`
and `install` give it the result (`installed`, `declined`, `failed`, `offline`, `none` or `skipped`) and the ids, `check` gives it
the ids that have an update, `update` the result.

Downloads run in the background, so the client stays usable. Every library is checked against the registry's signature and its
SHA-256 before it is installed, into `libs/` in the data folder, which both clients share. An updated library is used from the next
start.

## Examples

```
/lib
% library     range   installed decision  updates  folder
% tf-lib      ^5.0.8  5.0.8     installed ask      ~/.wpmu/libs/...
% cairn-tf    ^0.1.0  0.1.0     installed ask      ~/.wpmu/libs/...
% mudlet-lua  ^5.1.2  -         declined  ask      (missing)
...
/lib decide mudlet-lua ask
/lib install mudlet-lua
/lib autoupdate off
```

## Functions

| function | returns |
|---|---|
| `lib_needs()` | the ids of the libraries this client uses |
| `lib_missing()` | the ids missing and not declined |
| `lib_state(id)` | `ok`, `missing`, `outdated` (installed, but a version this client cannot use) or `unknown` |
| `lib_dir(id)` | the library's folder, or empty |
| `lib_version(id)` | the installed version, or empty |
| `lib_decision(id)` | `installed`, `declined` or `ask` |
| `lib_autoupdate(id)` | `ask`, `on` or `off` |
| `lib_check_due()` | 1 when a day has passed since the last update check |

They read the `wpstate_` variables, so a `/set` of one in your startup file counts for the session.

## Details

* Decisions are kept in `state.json` in the data folder, shared by both clients ([[How the clients start]]).
* In wpmu without a terminal (`wpmu --headless`) nothing is asked: `offer` says what is missing and that `wpmu --fetch-libs --yes`
  installs it.
* `/lib` works in every start mode, safe mode included.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[Libraries]], [[How the clients start]], [[/wpask]], [[/wpstate]], [[/fetch_libs]]
