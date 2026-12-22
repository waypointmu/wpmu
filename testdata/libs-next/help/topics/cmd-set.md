---
title: /set and /unset
topics: /set, /unset, /setenv, /export
section: Commands
order: 100
---
# /set and /unset

`/set` creates or changes a global variable, or shows one. `/unset` removes it. `/export` hands a variable to programs you start with
`/sh`, and `/setenv` is the TinyFugue command for setting an environment variable.

## Usage

```
/set name=value
/set name value
/set name
/unset name
/export name
/setenv name=value
```

* `/set name=value` and `/set name value` set the variable. In the first form, no spaces are allowed before the `=`; everything after it,
  spaces included, is the value.
* `/set name` shows the variable as `% name=value`, or `% name not set globally`.
* `/unset name` removes the variable.
* `/export name` marks an existing global variable so that programs started by `/sh` and `/quote !` see it in their environment.

## Examples

```
/set target=orc
/set mood happy as a clam
/def status = /echo hunting the %target, feeling %mood
/status
/set target
```

```
hunting the orc, feeling happy as a clam
% target=orc
```

Values are text. Do arithmetic with `$[...]` (or `/test`):

```
/set hp=40
/def hurt = /set hp=$[hp - {1}]%; /echo hp is now %hp
/hurt 7
```

```
hp is now 33
```

Export a variable to the shell:

```
/set mudname=Arcadia
/export mudname
/sh echo "the shell sees $mudname"
```

```
the shell sees Arcadia
```

## Details

* **Names** start with a letter or `_` and continue with letters, digits and `_`; anything else prints `% SET: illegal variable name`.
  Names are case-sensitive. Avoid `L`, `R` and names like `P1` or `L2`: you can set them, but `%L` and the like mean something else in
  substitution, and you are warned.
* **Special variables** such as `wrap`, `more`, `borg` and `sub` control the client. Setting one checks the value: `/set wrap=maybe`
  prints `% Invalid wrap value "maybe".  Valid values are: off (0), on (1)` and changes nothing. See [[Special variables]], and
  [[Setting shortcuts]] for the one-word commands that set many of them.
* **A space before `=`** makes the `=` part of the value: `/set hp =5` sets `hp` to `=5`, with a warning.
* **Inside macros**, `/set` still sets a global variable. Use `/let` for a variable that belongs only to the running macro; see
  [[/let]].
* `/set` returns 1 when it set the variable. `/unset` returns 1 when it removed one and 0 when there was none. Numeric special variables
  that must stay positive (such as `isize`) cannot be unset.
* `/set` with nothing after it does nothing; to see all your variables, use [[/listvar]].
* **`/setenv`** sets the variable just as `/set` does and exports it, so programs started by `/sh` and `/quote !` see it in their
  environment (TinyFugue's `/setenv`). It stays exported when you change it later with `/set`.
* `/export` of a variable that does not exist prints `% EXPORT: name not defined.` Running programs is subject to the client's
  permissions; see [[Security and permissions]].

## Compatibility

Mostly TinyFugue-compatible. One difference: `/set` with no arguments does not list the variables (use `/listvar`).

## See also

[[Variables]], [[/let]], [[/listvar]], [[/toggle]], [[Special variables]], [[Setting shortcuts]], [[/sh and /sys]]
