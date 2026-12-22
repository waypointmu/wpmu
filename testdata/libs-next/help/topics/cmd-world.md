---
title: /world
topics: /world
section: Commands
order: 100
---
# /world

Goes to a world: if it is already connected, brings it to the front; if not, connects to it.

## Usage

```
/world [-lqxfbn] [world]
/world [-lqxfb] host port
```

## Options

| Option | Meaning |
|---|---|
| `-l` | do not log in automatically (passed to [[/connect]]) |
| `-q` | quiet: passed to [[/connect]] (hide the login text) or to [[/fg and /bg|/fg]] |
| `-x` | connect with TLS |
| `-f` | bring the new connection to the front |
| `-b` | connect in the background |
| `-n` | passed to `/fg` when the world is already open |

## Examples

```
/world Cave
/world -b Hub
/world
```

## Details

* `/world name` checks `is_open(name)`. If the world has a connection, it runs `/fg` with `-n` and `-q` if you gave them; otherwise `/connect` with whichever of `-l`, `-q`, `-x`, `-f` and `-b` you gave.
* With no world, `/world` picks the first world that `/listworlds -s` lists (alphabetical order), skipping `DEFAULT`.
* `/world host port` connects to an address without saving it, like `/connect host port`.
* It is a library macro; it returns what `/fg` or `/connect` returned.

## Compatibility

TinyFugue-compatible.

## See also

[[/connect]], [[/fg and /bg]], [[/reconnect]], [[/listsockets]], [[Worlds]]
