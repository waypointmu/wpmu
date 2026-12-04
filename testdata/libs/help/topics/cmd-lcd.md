---
title: /lcd, /cd and /pwd
topics: /lcd, /cd, /pwd
section: Commands
order: 100
---
# /lcd, /cd and /pwd

Change or show the folder WaypointMU works in: where relative file names for `/load`, `/log`, `/quote`, `tfopen()` and the shell commands start.

## Usage

```
/lcd [folder]
/cd [folder]
/pwd
```

## Examples

```
/lcd ~/mud/logs
/pwd
/Users/me/mud/logs
/lcd
% Current directory is /Users/me/mud/logs
```

Go back to your home folder:

```
/cd
```

## Details

* `/lcd folder` changes the folder. A leading `~` means your home folder. It returns 1 on success; a folder that does not exist prints a warning and returns 0.
* `/lcd` with no folder prints the current folder.
* `/cd` is a library command: `/cd folder` is `/lcd folder`, and `/cd` alone goes to `%HOME`.
* `/pwd` (also a library command) prints just the folder name, handy for `$(/pwd)`.
* The folder belongs to the whole program, not to one world.
* After `/restrict file` (or `/restrict world`) all three are refused, even just showing the folder.

## Compatibility

TinyFugue-compatible.

## See also

[[/load and related]], [[/sh and /sys]], [[Files and streams]], [[/restrict]]
