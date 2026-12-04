---
title: /send
topics: /send
section: Commands
order: 100
---
# /send

Sends a line of text to a game exactly as it is: it is not treated as a command, not checked against macros, and by default not shown
to your `SEND` hooks. Use it when the text starts with `/`, when it must go to a particular world, or when a script must be sure its
text reaches the game unchanged.

## Usage

```
/send [-wworld | -W | -Ttype] [-n] [-h] text
```

## Options

| Option | Meaning |
|---|---|
| `-wworld` | send to that world; `-w` alone (or no `-w`) means the current world |
| `-W` | send to every connected world |
| `-Ttype` | send to every connected world whose type matches the glob pattern (such as `-Ttiny*`) |
| `-n` | send without an end-of-line |
| `-h` | let `SEND` hooks see the line first, as if you had typed it |

## Examples

```
/send look
/send /who
/send -wArcadia say Hello, Arcadia!
/send -W say Back in a minute.
```

The first sends `look` to the current world. The second sends the text `/who` itself, which typing it would not do (it would run a
command). The third and fourth send to one named world and to all of them.

In a macro:

```
/def heal = /send cast 'cure light' %1
/heal Bob
```

sends `cast 'cure light' Bob`.

## Details

* With no connection, `/send` prints `% send: Not connected.` and returns 0. It returns non-zero when the line was sent, so
  `/if /send ...` tests "is there a connection?", not what the game answered.
* With `-h`, a `SEND` hook that matches takes the line over, and it is not sent (unless the hook was defined with `-q`).
* Plain text typed at the prompt, or in a macro body, also goes to the game, but it is checked against your `SEND` hooks first. `/send`
  skips that unless you give `-h`.
* `/send` with text from a trigger is safe: the text is never run as a command.
* `send(text [, world [, flags]])` does the same as a function; the flags are `h` (run hooks) and `u` (no end-of-line).

## Compatibility

TinyFugue-compatible. It comes from the standard library.

## See also

[[/echo]], [[/hook]], [[Hooks]], [[Worlds]], [[Connecting to a game]], [[Matching and evaluation functions]]
