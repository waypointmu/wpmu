---
title: /paste
topics: /paste, /endpaste, /_paste
section: Commands
order: 100
---
# /paste

Sends a block of text you paste in (a description, a program, a poem) to the game line by line, optionally with a prefix in front of each line.

## Usage

```
/paste [-spntxqh] [-wworld] [-eend] [-aabort] [prefix]
```

## Options

| Option | Meaning |
|---|---|
| `prefix` | text put in front of each line, followed by a blank (the default is described below) |
| `-n` | no prefix at all |
| `-s` | keep blanks at the end of lines (they are removed otherwise) |
| `-p` | paragraph mode: join lines into one until a blank line |
| `-t` | join wrapped lines that were indented (see below) |
| `-x` | run each line as a command instead of sending it |
| `-wworld` | send to this world instead of the current one |
| `-h` | send through `SEND` hooks |
| `-eend` | the line that ends pasting (default `/endpaste`; `.` always works too) |
| `-aabort` | the line that cancels pasting (default `/abort`) |
| `-q` | do not print the "Entering paste mode" message |

## Examples

```
/paste
```

```
% Entering paste mode.  Type "/endpaste" or "." to end, or "/abort"
  to abort.
```

(It is one line on screen.) Now paste, then type `.` alone on a line. Each line goes out as `:| line`; give a prefix that suits your game, or `-n` for none.

```
/paste -n               send the lines exactly as pasted
/paste @emit            prefix each line with "@emit "
/paste -p -n            reflow paragraphs into single lines
/paste -x -n            run a pasted script line by line
```

## Details

* The default prefix is the value of `%paste_prefix`; when that is not set it is a colon followed by a bar, `:|`. The prefix applies with `-x` too, so use `-x -n` to run lines as they are.
* Pasting ends at the end line or `.`; `/paste` returns 1. The abort line stops it and returns 0; lines already sent stay sent.
* Typing `/quit` or `/help` while pasting only prints a reminder of how to finish.
* **Paragraph mode** (`-p`) joins lines with blanks. A blank line sends the paragraph collected so far, followed by an empty line (just the prefix); the last paragraph is sent when you finish.
* **Indent mode** (`-t`) is for text that was wrapped with a hanging indent: a line that starts with at least as many blanks as the text collected so far is long is a continuation, and the text after those columns is added on; any other line sends what was collected and starts a new one.
* `-p` and `-t` cannot be combined, nor `-x` and `-w`.
* Lines are sent to the current world unless you give `-w`.
* `/endpaste` is not a command, only the default end line. `/_paste` is the library macro that sends one line; you can redefine it to treat lines differently.

## Compatibility

TinyFugue-compatible (a library macro).

## See also

[[/cat]], [[/send]], [[Special variables]]
