---
title: System functions
topics: system functions, getpid(), gethostname(), systype(), nmail(), nlog()
section: Functions
order: 110
---
# System functions

These functions tell a script about the computer and the session it runs in: the process number, the machine's name, the kind of
system, and how many mail files and log files are being watched or written.

## getpid()

`getpid()` returns the process number of the running client. It is handy for a file name that no other copy of the client will use.

```
/echo $[getpid() > 0]
/echo $[strcat("/tmp/notes-", getpid(), ".txt") =/ "/tmp/notes-*.txt"]
```

Output:

```
1
1
```

## gethostname()

`gethostname()` returns the name of the computer the client runs on, or an empty string if it cannot be found. One startup file can
use it to behave differently on different machines.

```
/echo $[strlen(gethostname()) > 0]
```

Output:

```
1
```

## systype()

`systype()` returns the kind of operating system. WaypointMU always answers `unix`, on every system it runs on, Windows included,
so that TinyFugue scripts that test for `unix` take their usual path.

```
/echo $[systype()]
```

Output:

```
unix
```

## nmail()

`nmail()` returns how many of the mail files you have asked the client to watch hold mail you have not read. It is the number behind
the `@mail` status field. Which files are watched is set by the `MAIL` and `TFMAILPATH` variables; see [[Mail checking]].

```
/echo unread mailboxes: $[nmail()]
```

Output:

```
unread mailboxes: 0
```

## nlog()

`nlog()` returns how many log files are open. It is the number behind the `@log` status field. Two `/log` commands writing to the
same file count as two.

```
/echo logs: $[nlog()]
/log /tmp/session.log
/echo logs: $[nlog()]
/log off
/echo logs: $[nlog()]
```

Output:

```
logs: 0
% Logging to file /tmp/session.log
logs: 1
logs: 0
```

## Compatibility

TinyFugue-compatible, except that `systype()` is always `unix`.

## See also

[[Functions]], [[/log]], [[Mail checking]], [[The status line]], [[/sh and /sys]]
