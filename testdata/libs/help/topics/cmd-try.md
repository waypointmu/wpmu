---
title: /try
topics: /try, /catch, /throw, /endtry, errors, error handling
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /try

Catch a script error and carry on, or raise one of your own.

## Usage

```
/try %; commands %; /catch [name] %; commands %; /endtry
/throw text
```

## Examples

```
/def demo = \
    /try %; \
        /throw no gold%; \
        /echo not reached%; \
    /catch e %; \
        /echo caught: $[map_get(e, "message")]%; \
    /endtry
/demo
caught: no gold
```

A missing file that does not matter:

```
/def extra = \
    /try%; /load -q nothing.tf%; \
    /catch e%; /echo optional: $[map_get(e, "kind")]%; \
    /endtry
/extra
optional: load
```

## Details

* If a command in the `/try` part hits an error, the `/catch` part runs instead of the message being shown.
* `name` is a map with `message`, `kind`, `file` and `line`.
* `/throw` raises an error yourself (`kind` is `throw`). Outside a `/try` it prints as any error does.
* A command that merely fails (status 0) is not an error.

## Compatibility

Not in TinyFugue.

## See also

[[Debugging scripts]], [[/return and /result]], [[Lists, maps and containers]]
