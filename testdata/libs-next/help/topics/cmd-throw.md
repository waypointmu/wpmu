---
title: /throw
topics: /throw
section: Commands
order: 100
---
# /throw

Raise an error from a macro.

## Usage

```
/throw text
```

## Details

The macro stops at once. If something above it is catching errors, it receives `text`; otherwise the message is printed and the run is abandoned.

## Examples

```
/def need = /if ({#} < 1) /throw a name is needed%; /endif
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/def]], [[/if]]
