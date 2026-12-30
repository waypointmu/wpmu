---
title: /grant
topics: /grant
section: Commands
order: 100
---
# /grant

Answer for yourself what a loaded script is allowed to do.

## Usage

```
/grant [-d] [-w<world>] script permission...
```

## Details

Gives the loaded script the named permissions, such as `fs:read` or `script.lua`. With `-d` it denies them. With `-w` the answer holds for one world only. Only you, or a system or administrator file, can grant.

## Examples

```
/grant mytriggers.tf fs:read
/grant -d mytriggers.tf script.lua
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/script]], [[/lane]], [[/restrict]]
