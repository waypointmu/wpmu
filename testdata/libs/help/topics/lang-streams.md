---
title: Files and streams
topics: streams, tfio, tfout, tferr, alert, file, files, filenames, filename expansion, redirection
section: Scripting language
order: 200
---
# Files and streams

Everything a command prints goes to a **stream**, and scripts can open streams of their own to read and write files, run shell commands,
or pass lines between macros. This page explains the standard streams, the file functions, pipes between commands, and how file names
are written.

## The standard streams

Every stream has a handle. Four are always there:

| Handle | Name | What it is |
|---|---|---|
| `"o"` | tfout | normal output: `/echo` and most commands write here |
| `"e"` | tferr | errors and warnings; always shown on the screen |
| `"a"` | alert | short notices shown in the status area |
| `"i"` | tfin | the input of a command at the end of a pipe (`%\|`) |

`/echo` picks the stream with an option: `-e` writes to tferr, `-A` to the alert stream, and `-wworld` puts the text in that world's
window as if it were game output. See [[/echo]].

In wpmu an alert appears on the status line for `%alert_time` seconds (5 by default) in the `%alert_attr` attributes. In the WaypointMU
Client it appears as a notice in the status bar.

## Reading and writing files

`tfopen(name, mode)` opens a file and returns a numeric handle, or -1 if it cannot (with a message saying why).

| Mode | Opens |
|---|---|
| `"r"` | a file for reading |
| `"w"` | a file for writing, emptying it first |
| `"a"` | a file for writing at its end |
| `"p"` | a shell command; you read its output |
| `"P"` | a shell command; you can also write to its input |
| `"q"` | a queue in memory (also what `tfopen()` with no arguments gives) |

`tfwrite(handle, text)` writes one line. `tfread(handle, variable)` reads the next line into the variable and returns its length, or -1 at
the end. `tfclose(handle)` closes the stream; always close a file you wrote, so that everything reaches the disk.

```
/def writeit = \
  /let f=$[tfopen("notes.txt", "w")]%; \
  /test tfwrite(f, "first line")%; \
  /test tfwrite(f, "second line")%; \
  /test tfclose(f)
/def readit = \
  /let f=$[tfopen("notes.txt", "r")]%; \
  /while (tfread(f, line) >= 0) /echo got: %line%; /done%; \
  /test tfclose(f)
/writeit
/readit
```

```
got: first line
got: second line
```

Test `tfread()` with `>= 0`, not just for truth: an empty line has length 0. [[File and stream functions]] lists every function, including
`tfflush()` and `tfreadable()`.

## Queues

A queue is a stream that lives in memory. Lines you write come back out, in order, when you read. Reading an empty queue returns -1, but
you can write more later:

```
/def queue_demo = \
  /let h=$[tfopen()]%; \
  /test tfwrite(h, "alpha")%; \
  /test tfwrite(h, "beta")%; \
  /while (tfread(h, x) >= 0) /echo q: %x%; /done%; \
  /test tfclose(h)
/queue_demo
```

```
q: alpha
q: beta
```

## Shell commands

Mode `"p"` runs a command through the shell and lets you read its output; `tfclose()` then returns the command's exit status:

```
/def shell_demo = \
  /let h=$[tfopen("echo one; echo two", "p")]%; \
  /while (tfread(h, l) >= 0) /echo pipe: %l%; /done%; \
  /echo status $[tfclose(h)]
/shell_demo
```

```
pipe: one
pipe: two
status 0
```

`/sh` and `/quote !command` also run shell commands (see [[/sh and /sys]] and [[Timers and processes]]).

## Pipes between commands

`command1 %| command2` runs the first command, collects everything it wrote to tfout, and gives those lines to the second command, which
reads them with `tfread()` and no handle:

```
/def src = /echo apple%; /echo banana
/def sink = /while (tfread(line) >= 0) /echo [%line]%; /done
/src %| /sink
```

```
[apple]
[banana]
```

The `$(command)` form captures a command's output the same way and puts it into the line, joined with spaces:

```
/def lines = /echo one%; /echo two
/def joined = /echo joined: $(/lines)
/joined
```

```
joined: one two
```

Text sent to the game has no stream, so it cannot be piped. Neither side of a pipe can be a bare `/if` or `/while`: put the loop in a
macro, as above.

## Silencing a macro's output

`tfclose("o")` inside a macro hides everything that macro, and the commands it calls, would print for the rest of its run. It is useful
for a helper that calls a chatty command:

```
/def hush = /test tfclose("o")%; /echo you will not see this
/hush
```

tferr cannot be closed, so errors still show.

## File names

* A name starting with `~/` is in your home folder, and `~user/` in another user's home folder. The `filename()` function expands a name
  the same way.
* `/load` and `/quote 'file` look for a relative name in the current folder first, then in the library folders (where the script library lives; see
  [[Libraries]]).
* `/lcd` changes the current folder (see [[/lcd, /cd and /pwd]]).

## Permissions

Your own scripts may read and write files and run shell commands. `/restrict` can take that away for the rest of the session (see
[[/restrict]]): with file access restricted, `tfopen()` fails for everything except queues. Scripts that a game sends you run in that
world's sandbox and cannot reach your files; see [[Security and permissions]].

## Common mistakes

* Forgetting `tfclose()` after writing, then reading the file back and finding it short.
* `tfwrite(f, "%x")` inside a macro writes the value of `x`, not the text `%x`: write `%%x`.
* A function result that starts with `-` given straight to `/echo` (`/echo $[tfopen(...)]` when it fails gives `/echo -1`) is read as an
  option. Write `/echo -- $[...]`.

## Compatibility

TinyFugue-compatible.

## See also

[[File and stream functions]], [[/echo]], [[/load and related]], [[/log]], [[/liststreams]], [[Timers and processes]],
[[Substitution]]
