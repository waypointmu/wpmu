---
title: /ref
topics: /ref
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /ref

Let a macro change a variable that belongs to its caller.

## Usage

```
/ref local=name
```

## Example

```
/def incr = /ref n=%{1}%; /test ++n
/set hits=0
/incr hits
/set hits
% hits=1
```

## Details

* `local` becomes a local name for the variable `name`: the one `%{name}` would read at that point, a local of this macro or of a
  caller, else the global (which is made when first assigned).
* `/ref n=n` means the outer `n`. A reference to a reference reaches the real variable.
* The reference lasts as long as a `/let` made in the same place would. `/let` writes through it; `/set` and `/unset` act on the
  global of the local's name, as they do beside any local.
* It gives no extra rights: every read and write is checked as one of the real variable.

## Compatibility

Not in TinyFugue.

## See also

[[/let]], [[/set]], [[Variables]]
