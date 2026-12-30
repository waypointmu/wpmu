---
title: /whence
topics: /whence
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /whence

Say where a macro was defined.

## Usage

```
/whence name
```

## Example

```
/def q = /:
/whence q
```

It prints the file and line, or where the definition came from when it was not a file.

## Compatibility

Not in TinyFugue.

## See also

[[/list]], [[/script and /unload]]
