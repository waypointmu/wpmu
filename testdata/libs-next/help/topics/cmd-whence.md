---
title: /whence
topics: /whence
section: Commands
order: 100
---
# /whence

Say where a macro or variable was defined.

## Usage

```
/whence [-m|-v|-p] name
```

## Details

Without an option every kind of thing with that name is reported. `-m` asks about a macro (`#number` picks one by number), `-v` about a variable.

## Examples

```
/def greet = /echo hello
/whence greet
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/list]], [[/def]]
