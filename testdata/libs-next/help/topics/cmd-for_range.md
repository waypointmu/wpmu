---
title: /for_range
topics: /for_range
section: Commands
order: 100
---
# /for_range

Run a body once for each whole number in a range.

## Usage

```
/for_range name first last body
```

## Details

`name` is a variable that takes each number from `first` to `last`. `first` and `last` are whole numbers. When `first` is greater than `last` the body does not run.

## Examples

```
/for_range i 1 3 /echo step %i
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/for]], [[/while]]
