---
title: /protect and /lockset
topics: /protect, /lockset
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /protect and /lockset

Stop lower-ranked scripts from changing, using or seeing a name of yours.

## Usage

```
/protect -l level[:lane] [-core] [-lib name] [-export] [name...]
/lockset name
```

## Levels

| level | lower ranks |
|---|---|
| `open` | may do anything (but `untrusted` cannot replace your names) |
| `hook` | may add their own definition for their own use, not change yours |
| `lock` | may use it, not change it |
| `private` | do not see it: it behaves as not defined |

## Example

`/lockset` keeps a global variable from being changed by scripts with lower rights. It does not stop you:

```
/set zz=1
/lockset zz
/set zz=2
/set zz
% zz=2
```

## Details

* `:lane` names the highest rank the rule applies to; without it, every rank below yours.
* `-core` means every built-in command, `-lib name` everything in a library, and `-export name` lets lower ranks call a macro
  with your rights (it must check what it is given).

## Compatibility

Not in TinyFugue.

## See also

[[Script security]], [[/lane, /allow and /deny]]
