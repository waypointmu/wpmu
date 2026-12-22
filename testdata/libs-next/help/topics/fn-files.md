---
title: File and stream functions
topics: file functions, tfopen(), tfclose(), tfread(), tfwrite(), tfflush(), tfreadable(), fwrite(), filename()
section: Functions
order: 70
---
# File and stream functions

A stream is something a script can read lines from or write lines to: a file, the output of a program, or a queue of lines kept in
memory. These functions open, read, write and close streams. With them a script can keep notes, read a list from disk, or capture
what a shell command prints. [[Files and streams]] explains streams and redirection in general.

Three streams are always open and have one-letter names: `i` the input (the left side of a `%|` pipe while the command at its
right runs, the keyboard otherwise), `o` the normal output, and `e` the error output. A stream
you open gets a number, its handle. Handles count up from 1 and are not reused during a session.

These functions do not stop your script when something goes wrong. They print a message and return -1 (or 0, for `fwrite()`), so
check the result when it matters. A result of -1 at the very start of an `/echo` line is read as an option, so the examples put
`r=` in front of such numbers.

Opening a file or running a program can be refused by `/restrict` or by the client's permissions: see [[/restrict]] and
[[Security and permissions]].

## tfopen()

`tfopen(name, mode)` opens a stream and returns its handle, or -1 if it cannot. The modes are:

| mode | opens |
|---|---|
| `r` | the file `name` for reading |
| `w` | the file `name` for writing; an existing file is emptied at once |
| `a` | the file `name` for adding lines at the end |
| `p` | a pipe: runs `name` as a shell command and reads what it prints |
| `q` | a queue: lines you write are kept in memory to be read back; `name` is only a label |

`tfopen()` with no arguments opens an unnamed queue. A file name may start with `~` for your home directory (see `filename()`
below).

```
/test h := tfopen("/tmp/notes.txt", "w")
/echo handle ok: $[h > 0]
/echo wrote: $[tfwrite(h, "buy oil")] $[tfwrite(h, "sell ring")]
/echo closed: $[tfclose(h)]
/echo r=$[tfopen("/tmp/no-such-dir/x", "r")]
```

Output:

```
handle ok: 1
wrote: 1 1
closed: 0
% tfopen: /tmp/no-such-dir/x: No such file or directory
r=-1
```

A queue and a pipe:

```
/test q := tfopen("jobs", "q")
/test tfwrite(q, "kill orc")
/test tfwrite(q, "loot orc")
/echo $[tfread(q, job)] [%{job}] $[tfread(q, job)] [%{job}]
/echo r=$[tfread(q, job)]
/test p := tfopen("echo hi; echo there", "p")
/echo $[tfread(p, l)] [%l] $[tfread(p, l)] [%l] r=$[tfread(p, l)]
```

Output:

```
8 [kill orc] 8 [loot orc]
r=-1
2 [hi] 5 [there] r=-1
```

## tfclose()

`tfclose(handle)` flushes and closes a stream. It returns 0, or -1 for a handle that is not open (with a "bad handle" message). The
error stream `e` cannot be closed. Closing `o` inside a macro silences the rest of that macro's output.

## tfwrite()

`tfwrite(handle, text)` writes `text` and a line break to a stream and returns 1, or -1 if the handle is closed, unknown or open
for reading. `tfwrite(text)` writes to the normal output, like `echo()`. Writing to `e` shows the text as an error line. When a line
goes to a file or a program, its display attributes are left out.

```
/test tfwrite("to the screen")
/test tfwrite("o", "with an explicit handle")
/echo r=$[tfwrite(12345, "x")]
```

Output:

```
to the screen
with an explicit handle
% tfwrite: 12345: bad handle
r=-1
```

## tfread()

`tfread(handle, name)` reads the next line of a stream into the variable `name` and returns the length of the line. An empty line
returns 0, which is still a success; the end of the stream, or an error, returns -1. Give the variable as a bare name, not as `%name`.
If no local variable of that name exists, a global one is set. After -1 at the end of a file, close the stream.

`tfread(name)`, with no handle, and `tfread("i", name)` read the input stream: in a command at the right of a `%|` pipe, the
lines the left side wrote (this is how the library's `/head`, `/wc` and `/copyio` read a pipe); anywhere else, the keyboard. The
keyboard works only from a command you typed, never from a trigger, hook or timer, where it returns -1.

```
/test w := tfopen("/tmp/rooms.txt", "w")
/test tfwrite(w, "The Great Hall")
/test tfwrite(w, "")
/test tfwrite(w, "Armory")
/test tfclose(w)
/test r := tfopen("/tmp/rooms.txt", "r")
/while (tfread(r, room) >= 0) /echo room: [%{room}]%; /done
/test tfclose(r)
```

Output:

```
room: [The Great Hall]
room: []
room: [Armory]
```

## tfreadable()

`tfreadable(handle)` returns 1 if `tfread()` would answer at once and 0 if it would have to wait. Files and queues always answer at
once, so they give 1, even after the last line (the next read then returns -1). It matters for a pipe whose program has not printed
anything yet, and for the keyboard. Loop on the result of `tfread()`, and use `tfreadable()` only to avoid waiting.

## tfflush()

`tfflush(handle)` writes out anything a stream is holding and returns 1. `tfflush(handle, flag)` turns automatic flushing after
every line on (`1` or `on`) or off (`0` or `off`). Files opened with `w` or `a` flush after every line unless you turn it off, which
is worth doing when you write many lines at once. It has no effect on `r`, `p` and `q` streams. Closing a stream flushes it too.

```
/test h := tfopen("/tmp/big.txt", "w")
/echo $[tfflush(h, "off")] $[tfwrite(h, "line 1")] $[tfflush(h)]
/test tfclose(h)
```

Output:

```
1 1 1
```

## fwrite()

`fwrite(file, text)` adds one line to the end of a file in a single step: it opens the file, writes `text` and a line break, and
closes it. It returns 1, or 0 if the file cannot be opened. It never empties the file. For many lines, open the file once with
`tfopen()` instead.

```
/test fwrite("/tmp/kills.txt", "orc, 12:03")
/test fwrite("/tmp/kills.txt", "troll, 12:09")
/test h := tfopen("/tmp/kills.txt", "r")
/echo $[tfread(h, a)] [%a] $[tfread(h, b)] [%b]
/test tfclose(h)
```

Output:

```
10 [orc, 12:03] 12 [troll, 12:09]
```

## filename()

`filename(path)` returns `path` with a leading `~` replaced by your home directory, or `~user` by that user's home directory. Every
function and command that takes a file name already does this; call `filename()` when you need the expanded text. Other
shell-style expansions, such as `$HOME`, are not done.

```
/echo $[filename("~/logs") !~ "~/logs"] $[filename("/var/tmp/x")]
```

Output:

```
1 /var/tmp/x
```

## Compatibility

TinyFugue-compatible.

## See also

[[Functions]], [[Files and streams]], [[/liststreams]], [[/log]], [[Option parsing with getopts()]]
