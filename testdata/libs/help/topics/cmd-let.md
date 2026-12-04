---
title: /let
topics: /let
section: Commands
order: 100
---
# /let

Creates a local variable: one that belongs to the running macro and disappears when the macro ends. Use it for working values inside a
macro, so you do not overwrite global variables by accident.

## Usage

```
/let name=value
/let name value
/let name
```

The first two forms set the variable, as `/set` does. `/let name` shows the local variable, or `% name not set locally`.

## Examples

```
/def lt = /let a=1%; /let b 2%; /echo %a %b
/lt
```

```
1 2
```

A macro called from another one can read the caller's locals, but a `/let` in the called macro makes a new variable of its own:

```
/def inner = /echo inner sees count=%count%; \
  /let count=99%; /echo inner now count=%count
/def outer = /let count=3%; /inner%; \
  /echo outer still has count=%count
/outer
```

```
inner sees count=3
inner now count=99
outer still has count=3
```

A local with the same name as a global hides the global while the macro runs, and you are warned (the warning is one line on
screen):

```
/set target=global
/def hunt = /let target=rat%; /echo hunting the %target
/hunt
```

```
% hunt: Warning:  Local variable "target" overshadows global
variable of same name.
hunting the rat
```

The global `target` is still `global` afterwards.

## Details

* When a variable is read, the running macro's locals are searched first, then those of the macro that called it, and so on outwards,
  and finally the globals.
* `/let` always creates or changes a variable in the running macro, never in its caller and never a global.
* A command line you type (or one a file runs) is a scope of its own, as in TinyFugue: a `/let` typed at the prompt lasts until the end
  of that line, so `/let x=1%; /echo %x` prints 1, and on the next line `%x` is the global again. It never hides a global for later
  lines, and `/unset` always reaches the global.
* `/eval` text and the body of a `/while` loop share the locals of the macro they run in.
* The warning about overshadowing comes from the `SHADOW` hook; define your own `SHADOW` hook to change or silence it.
* Names follow the rules of [[/set and /unset]]. `/let` returns 1 when it set the variable.
* Special variables such as `wrap` should be changed with `/set`: a local of that name only hides the setting from your own code.

## Compatibility

TinyFugue-compatible.

## See also

[[Variables]], [[/set and /unset]], [[How a macro body runs]], [[/for]]
