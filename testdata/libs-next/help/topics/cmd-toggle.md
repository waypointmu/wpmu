---
title: /toggle
topics: /toggle
section: Commands
order: 100
---
# /toggle

Flips a variable between off and on: a value that is not zero becomes 0, and 0 becomes 1. Handy on a key, to switch a setting of your
own or one of the client's on and off.

## Usage

```
/toggle variable
```

Give the variable's name without `%`.

## Examples

```
/def show = /echo brief=%brief more=%more
/toggle brief
/show
/toggle brief
/show
/toggle more
/show
```

```
brief=1 more=off
brief=0 more=off
brief=0 more=on
```

On a key (Escape, then `t`):

```
/def -b'^[t' = /toggle brief
```

## Details

* A variable that does not exist yet becomes 1. So does one with an empty value, or a value that is not a number.
* Special on/off variables such as `more`, `visual` or `borg` flip between `off` and `on`.
* The variable is assigned in the expression sense: if the running macro has a local variable of that name, the local is changed;
  otherwise the global is.
* `/toggle` with no name is an error.

## Compatibility

TinyFugue-compatible. It comes from the standard library; WaypointMU runs it natively.

## See also

[[/set and /unset]], [[Setting shortcuts]], [[Variables]], [[Key bindings in scripts]]
