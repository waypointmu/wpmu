---
title: /offer and /unoffer
topics: /offer, /unoffer
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /offer and /unoffer

Let Lua and JavaScript call one of your TF macros.

## Usage

```
/offer name...
/unoffer name...
```

## Example

```
/def add = /return {1} + {2}
/offer add
/unoffer add
```

## Details

Only macros you offer can be called. Defining the macro again withdraws the offer.

## Compatibility

Not in TinyFugue.

## See also

[[/interop]], [[Lua scripting]], [[JavaScript scripting]]
