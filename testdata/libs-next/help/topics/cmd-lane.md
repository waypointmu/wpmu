---
title: /lane, /allow and /deny
topics: /lane, /allow, /deny
section: Commands
order: 100
---
# /lane, /allow and /deny

Lanes give scripts from different sources different rights. Most players never need them.

## Usage

```
/lane
/lane -r<rank> [-p'<glob>'] [-source=a,b] name
/lane -c name
/lane -w name
/lane -seal
/allow lane permission...
/deny lane permission...
/deny lane -c command...
```

## Details

* `/lane` alone lists the lanes.
* With `-r` it defines a lane. `-p` says which files belong to it and `-source` where the code comes from.
* `-c` shows what a lane may do, `-w` which lane a macro or variable belongs to, and `-seal` stops further changes.
* `/allow` and `/deny` add rules to a lane.

## Examples

```
/lane
/lane -c user
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/protect]], [[/lockset]], [[/grant]], [[/restrict]]
