---
title: /profile
topics: /profile
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /profile

Find out where your scripts spend their time.

## Usage

```
/profile [on | off | reset | report]
```

## Example

```
/def w = /test 1+1
/profile on
/w
/profile report
```

The report lists, for each script and macro, the number of calls, the time, the statements run, and for triggers how often they
were tried and matched.

## Compatibility

Not in TinyFugue.

## See also

[[Debugging scripts]], [[/script and /unload]]
