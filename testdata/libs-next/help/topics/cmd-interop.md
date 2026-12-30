---
title: /interop
topics: /interop
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /interop

Run a piece of Lua or JavaScript from a TF script.

## Usage

```
/interop [-v<var>] language code
```

`language` is `lua` or `js`. `-v` stores the result in a variable. The library's `/lua` and `/js` are shorter forms.

## Example

```
/interop -vn lua return 1 + 1
```

## Details

When the language is not there you see `% INTEROP: no interpreter for lua`.

## Compatibility

Not in TinyFugue.

## See also

[[/lua]], [[/js and /loadjs]], [[/offer and /unoffer]]
