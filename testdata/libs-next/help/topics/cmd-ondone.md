---
title: /ondone
topics: /ondone
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /ondone

Run something once, when a process ends, a connection attempt finishes or a file stream closes.

## Usage

```
/ondone -p<pid> = body
/ondone -c<world> = body
/ondone -h<handle> = body
```

## Example

```
/def demo = \
    /repeat -1 2 /echo tick%; \
    /ondone -p%? = /echo finished
/demo
tick
tick
finished
```

## Details

In the body `event_data()` is a map with `ok`, `reason` and `result`.

## Compatibility

Not in TinyFugue.

## See also

[[/repeat]], [[/ps]], [[/async and /await]]
