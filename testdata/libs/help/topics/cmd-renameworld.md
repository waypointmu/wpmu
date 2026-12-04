---
title: /renameworld
topics: /renameworld
section: Commands
order: 100
---
# /renameworld

Gives a world a new name, keeping everything else: its connection, its history and its macros.

## Usage

```
/renameworld [old] new
```

## Examples

```
/addworld Hub hub.example.org 4000
/renameworld Hub Nexus
/listworlds -s
```

```
% World renamed.
Nexus
```

With one name, the world in front is renamed: `/renameworld Nexus`.

## Details

* The new name follows the rules of [[/addworld]]: no blanks, not starting with `(`, and not `DEFAULT`. A name another world already has is refused.
* With one argument and no world in front: `no current connection: /renameworld <old> <new>`.
* A temporary world made by `/connect host port` becomes a normal world when you rename it, so it is no longer forgotten when its connection ends and [[/saveworld]] saves it.
* Returns 1 on success, 0 on failure.
* As with every change to worlds, save with [[/saveworld]] to keep it.

## Compatibility

TinyFugue-compatible.

## See also

[[/addworld]], [[/unworld and /purgeworld]], [[/listworlds]], [[Worlds]]
