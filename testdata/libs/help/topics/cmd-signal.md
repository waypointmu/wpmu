---
title: /signal
topics: /signal
section: Commands
order: 100
---
# /signal

TinyFugue's `/signal`, which sends a signal to the client's own process, is **not included** in WaypointMU's script library.

In wpmu, a script that needs it can run the shell's `kill` command on the program's own process number:

```
/eval /sh kill -l
/eval /sh kill -WINCH %{pid}
```

`%{pid}` stands for a process number you supply; `getpid()` gives WaypointMU's own.

## See also

[[Signals]], [[/sh and /sys]], [[/quit]]
