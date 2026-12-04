---
title: /emoji
topics: /emoji
section: Commands
order: 100
---
# /emoji

Finds emoji and their shortcodes, so you can type them in a world.

## Usage

```
/emoji [search words]
/emoji -c <category>
/emoji pick
```

## Options

| Option | Meaning |
|---|---|
| `-c <category>` | list one category (the start of its name is enough: `-c food`) |
| `pick` | open the emoji picker (wpmu: the same as Ctrl+X e) |

## Examples

```
/emoji party
% 🎉 :tada:  party popper
% 🥳 :partying_face:  partying face
/emoji -c flags
```

## Details

* With no argument it lists the categories.
* The search matches shortcodes, keywords and the emoji's name; every word must match.
* It shows at most 40 emoji. The output is only on your screen; nothing is sent.
* If the current world is not UTF-8 it says so: shortcodes are not converted there ([[Emoji]]).
* It is a WaypointMU command, not part of TinyFugue.

## See also

[[Emoji]]
