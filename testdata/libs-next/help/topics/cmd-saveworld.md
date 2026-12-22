---
title: /saveworld
topics: /saveworld
section: Commands
order: 100
---
# /saveworld

Writes your world definitions to a file, so they are there next time.

## Usage

```
/saveworld [-a] [file]
```

## Options

| Option | Meaning |
|---|---|
| `-a` | add to the end of the file instead of replacing it |

## Examples

```
/saveworld
/saveworld ~/backup-worlds.tf
/saveworld -a ~/more-worlds.tf
```

```
% Writing world definitions to /home/you/backup-worlds.tf
```

The file holds one line per world, in the form [[/listworlds]] `-c` prints:

```
/test addworld("Cave", "tiny", "cave.example.org", "4201")
```

## Details

* With no file name, `/saveworld` writes the file the `WORLDFILE` macro names. In both clients that is the shared world list,
  `worlds.tf` in the data folder (`~/.wpmu`; on Windows `%APPDATA%\WaypointMU`), which wpmu reads at start and the WaypointMU
  Client's world manager shows. See [[Worlds]]. If you already have a `~/tiny.world` and no `worlds.tf` yet, `WORLDFILE` stays
  `~/tiny.world`: nothing is moved. A startup file may define `WORLDFILE` again.
* Every defined world is written, `DEFAULT` included; temporary `(unnamedN)` worlds are not.
* A new file is created readable by you alone, because it contains passwords in plain text. Load the file back with `/loadworld` ([[/load and related]]) or just `/load`.
* Returns the number of worlds written. With `/restrict file` (or stricter) in effect it is refused ([[/restrict]]).

## Compatibility

TinyFugue-compatible.

## See also

[[/addworld]], [[/listworlds]], [[/load and related]], [[Worlds]], [[Startup files]]
