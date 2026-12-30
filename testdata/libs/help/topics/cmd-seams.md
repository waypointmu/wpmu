---
title: /seams
topics: /seams
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /seams

List what the client connects to the scripting engine, and what it does not.

## Usage

```
/seams
```

## Details

The list has one line for each part: the screen, the network, files, the shell, the web requests of `op_http()`, the translator of
`op_translate()` and so on, with whether it is connected. It explains most `not supported by this client` messages.

## Compatibility

Not in TinyFugue.

## See also

[[/features]], [[Commands that are not supported]]
