---
title: /load and related
topics: /load, /require, /require_once, /loaded, /loaddef, /loadtrig, /loadhook, /loadgag, /loadhilite, /loadbind, /loadworld
section: Commands
order: 100
---
# /load and related

`/load` runs a script file: the usual way to put your macros, triggers and settings into the client. `/require` loads a file only if it
has not been loaded already (`/require_once` does the same without a marker line), and the `/load...` shortcuts read back what the `/save...` commands wrote.

## Usage

```
/load [-qo] file
/require [-qo] file
/require_once file
/loaded token
/loaddef [file]
/loadtrig [file]
/loadgag [file]
/loadhilite [file]
/loadbind [file]
/loadhook [file]
/loadworld [file]
```

## Options

| Option | Meaning |
|---|---|
| `-q` | quiet: do not print `% Loading commands from file.` (for files this one loads, too) |
| `-o` | once: skip the file if it has already been loaded, by any means, and return 1; the file needs no `/loaded` line |

## Examples

A script file, `hello.tf`:

```
; greetings for the lobby
/def hello = \
    /echo Hello from the file, %1!

/echo (hello.tf loaded)
```

Load it and use what it defined:

```
/load hello.tf
/hello Bob
```

```
% Loading commands from hello.tf.
(hello.tf loaded)
Hello from the file, Bob!
```

A file meant to be loaded only once starts with `/loaded` and a token of its own; `once.tf`:

```
/loaded once.tf
/echo setting up once
```

```
/require once.tf
/require once.tf
```

```
% Loading commands from once.tf.
setting up once
% Loading commands from once.tf.
```

The second `/require` opens the file, sees the token has been loaded before, and stops at the `/loaded` line.

A file with no `/loaded` line can be loaded once with `-o`, or with `/require_once`. With `a.tf` holding one line, `/echo loaded-a`:

```
/load -q a.tf
/load -o a.tf
/require_once a.tf
/require -o a.tf
```

```
loaded-a
```

Only the first line ran the file; the other three found it already loaded.

## Details

* **How a file is read.** Each line is a command, run as if typed with substitution off. Blank lines are skipped, and so are lines
  starting with `;` or `#`, which makes them comments. Leading blanks are ignored. A line ending in `\` continues on the next line, so a
  long `/def` can be spread over several lines.
* **Where files are found.** A name starting with `/`, `.` or `~` is used as it is (`~` is your home folder). Any other name is looked
  for in the current folder and then in the library folders, so `/load tintin.tf` finds the library file. See [[Libraries]].
* **Errors.** A missing file prints `% LOAD: name: No such file or directory` and returns 0; a successful load returns 1.
* `/exit` in a file stops loading it; see [[/exit]].
* **`/require` and `/loaded`.** `/require` is `/load` for files that start with `/loaded token`. The token should be unique and contain
  no spaces; the file's own name is a good choice. A plain `/load` of the same file always runs it again.
* **`-o` and `/require_once`.** `/load -o` remembers each file by its full path, so two files with the same name in different folders are not mixed up, and it skips a file loaded any way before (typed, by a startup file or by another script). `/require -o` passes `-o` on. `/require_once file` is `/load -o file`; it is a macro of the cairn-tf library.
* **The shortcuts** load a default file when you give none: `/loaddef` reads `~/tiny.macros`, `/loadtrig` `~/tiny.trig`, `/loadgag`
  `~/tiny.gag`, `/loadhilite` `~/tiny.hilite`, `/loadbind` `~/tiny.bind`, `/loadhook` `~/tiny.hook` and `/loadworld` `~/tiny.world`.
  These names come from the macros `MACROFILE`, `TRIGFILE` and so on; redefine one to change it. Given a file, they are the same as
  `/load file`.
* `/loadworld` reads world definitions written by `/saveworld`; see [[Worlds]].
* The `LOAD` hook fires before a file is read, and `LOADFAIL` when it cannot be.
* Reading files is subject to the client's permissions; see [[Security and permissions]].

## Compatibility

TinyFugue-compatible, with `-o` and `/require_once` added. `/require` and `/loaded` come from the standard library and run natively; the other shortcuts are library macros.
Lua and JavaScript files are loaded with their own commands: [[/lua]] and [[/js and /loadjs]].

## See also

[[/save and related]], [[Startup files]], [[/exit]], [[Libraries]], [[The TinyFugue library]], [[Files and streams]]
