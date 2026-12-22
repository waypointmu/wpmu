---
title: /features
topics: /features
section: Commands
order: 100
---
# /features

See which optional capabilities this copy of the program has, or test for one in a script.

## Usage

```
/features [name]
```

## Examples

Both clients print this (one line, split here to fit):

```
/features
+256colors -core +float +ftime +history +IPv6 +locale -MCCPv1
+MCCPv2 +process -SOCKS +ssl +subsecond +TZ
```

Use a capability only when it is there:

```
/if /features ssl%; /then /connect -x mymud%; /endif
```

## What the names mean

| Name | Meaning |
|---|---|
| `256colors` | Colours beyond the basic 16 can be shown. |
| `core` | A debugging core dump on request ([[/core and /reboot]]). Never available. |
| `float` | Expressions can use real (decimal) numbers. |
| `ftime` | `ftime()` can format times. |
| `history` | Input and output history ([[History]]). |
| `IPv6` | Connections over IPv6. |
| `locale` | Character handling follows your locale. |
| `MCCPv1` | The old version 1 of game-side compression. Not offered. |
| `MCCPv2` | Game-side compression (MCCP version 2). |
| `process` | Background processes: `/repeat` and `/quote`. |
| `SOCKS` | Connecting through a SOCKS proxy. Not offered; see [[Connecting through a proxy]]. |
| `ssl` | Encrypted (TLS) connections. |
| `subsecond` | Times and delays finer than a second. |
| `TZ` | Times follow your time zone. |

## Details

* With no name, `/features` prints the whole list, `+` for present and `-` for absent, and returns 1.
* With a name (any case), it prints nothing and returns 1 when the capability is present and 0 when it is absent or unknown.
* The `features()` function gives the same answers inside an expression.

## Compatibility

TinyFugue-compatible: the same names in the same order, so scripts that test them keep working.

## See also

[[/version and /ver]], [[Telnet and game protocols]], [[System functions]]
