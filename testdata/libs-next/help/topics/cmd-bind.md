---
title: /bind and /unbind
topics: /bind, /unbind
section: Commands
order: 100
---
# /bind and /unbind

Make a key run a command, or remove that binding.

## Usage

```
/bind sequence = command
/unbind sequence
```

## Examples

```
/bind ^Xh = /echo hello from a key
/bind ^[w = /input wave
/bind ^[OP = /help
/unbind ^Xh
```

The first binds Ctrl-X followed by h; the second Esc w (Alt-W on many terminals); the third the F1 key's sequence on xterm-style terminals.

## Key sequences

| Write | For |
|---|---|
| `^X` | Ctrl-X; `^?` is Delete |
| `^[` | Escape, which also starts the sequences of arrow and function keys |
| other characters | themselves |

A character can also be given by its code, `\033` (octal, with a leading 0), `\27` (decimal) or `\0x1b` (hex), but only inside the quotes of `/def -b'...'`; on a `/bind` line the command line's own backslash handling removes the backslash first, so use the `^` notation there.

## Details

* A binding is a macro: `/bind ^Xh = /echo hi` defines the same thing as `/def -b'^Xh' = /echo hi`. [[/listdef and the other lists|/listbind]] lists bindings and [[/purge and related|/purgebind]] removes several.
* Binding a sequence that is already bound replaces the old binding.
* `/unbind` removes the binding of exactly that sequence: `No binding for ^Xh` if there is none.
* When you press keys, the longest bound sequence wins; while what you have typed could still become a longer binding, the client waits for the next key.
* The command runs like a macro body; it can edit the input line with [[/input and /grab|/input]], [[/dokey]] and the `kb` functions ([[Input line functions]]). A number typed with Esc and digits before the key is passed to it as `%kbnum`.
* For named keys (F1, Home, the arrows) without knowing their sequences, use `/def -B` or the library's `key_` macros ([[Key bindings in scripts]]).
* Options before the sequence are accepted and ignored. Returns 1, or 0 when there is no sequence.
* The sequence a key sends depends on the client and your terminal: in wpmu, the terminal's; in the WaypointMU Client, the window translates keys into the same notation, and bindings work in its input line. See [[keys]] for each client's keys.

## Compatibility

TinyFugue-compatible.

## See also

[[/dokey]], [[Key bindings in scripts]], [[/def]], [[keys]], [[Input line functions]]
