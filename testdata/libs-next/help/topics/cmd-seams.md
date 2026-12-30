---
title: /seams
topics: /seams
section: Commands
order: 100
---
# /seams

Show which services the client provides to the script engine.

## Usage

```
/seams
```

## Details

Each line names a service, says whether it is present, and which commands and functions depend on it. A command that needs an absent service says it is not supported.

## Examples

```
/seams
/test echo(seam("mail"))
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/version]]
