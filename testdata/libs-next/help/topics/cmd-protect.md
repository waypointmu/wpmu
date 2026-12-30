---
title: /protect and /lockset
topics: /protect, /lockset
section: Commands
order: 100
---
# /protect and /lockset

Keep scripts with fewer rights from changing names and settings you rely on.

## Usage

```
/protect -l open|hook|lock|private[:lane] [-core] [-lib name] [-export] [name...]
/lockset [-tighten] name=value
```

## Details

* `/protect` sets how far a lower lane may go with a name: `open` anything, `hook` define its own of the name, `lock` only see and call it, `private` not even see it. `-export` marks a private library's macro as callable from outside.
* `/lockset` sets a variable and locks the setting.

## Examples

```
/protect -l lock greet
/lockset restrict=shell
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/lane]], [[/set]], [[/restrict]]
