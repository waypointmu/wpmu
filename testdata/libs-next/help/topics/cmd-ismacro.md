---
title: /ismacro and /isvar
topics: /ismacro, /isvar
section: Commands
order: 100
---
# /ismacro and /isvar

Test whether a macro or a variable exists, so a script can set something up only once or skip work that is not needed. Both are mostly
used as functions in expressions: `ismacro("name")` and `isvar("name")`.

## Usage

```
/ismacro [list options] name
/isvar name
```

`/ismacro` takes the selection options of [[/list]], so it can ask more than "is there a macro called this?": `ismacro("-t tg")` is
true only if `tg` is a trigger, and `ismacro("-h0 name")` only if it is not a hook.

## Examples

```
/def probe = /echo probing
/def check = \
  /if (ismacro("probe")) /echo probe exists%; /endif%; \
  /if (!isvar("target")) /echo no target yet%; /endif
/check
```

```
probe exists
no target yet
```

A library file that defines a default only when you have not defined your own:

```
/if (!ismacro("on_low_hp")) \
  /def on_low_hp = /echo You are hurt!%; \
/endif
```

## Details

* `/ismacro` returns the number of the matching macro (the last one, when several match), or 0. Any non-zero value counts as true.
* Invisible macros count: `ismacro("lp")` finds the library's `/lp`.
* `/isvar` returns 1 if a global variable of that name exists, even with an empty value, and 0 if it does not. A local `/let` variable
  does not count.
* As commands they print nothing; the answer is only in the return value (`%?`). In expressions, call them as functions.

## Compatibility

TinyFugue-compatible. Both come from the standard library; WaypointMU runs them natively.

## See also

[[/list]], [[/set and /unset]], [[/def]], [[Variables]], [[Functions]]
