---
title: /addtiny and the other world shortcuts
topics: /addtiny, /addlp, /addlpp, /adddiku, /addtelnet
section: Commands
order: 100
---
# /addtiny and the other world shortcuts

Define a world with its type already chosen, so you do not have to remember the `-T` option of [[/addworld]].

## Usage

```
/addtiny   [-pxe] [-ssrc] name [char pass] host port [file]
/addlp     ...same arguments...
/addlpp    ...
/adddiku   ...
/addtelnet ...
```

## Options

The same as [[/addworld]], except `-T`, which each shortcut supplies:

| Command | Same as | Login it gets |
|---|---|---|
| `/addtiny` | `/addworld -Ttiny` | sends `connect char pass` (MUSH, MUCK, MOO and other TinyMUD-style games) |
| `/addlp` | `/addworld -Tlp` | sends the character, then the password, on separate lines; `%lp` on |
| `/addlpp` | `/addworld -Tlpp` | the same two lines, with `%lp` off |
| `/adddiku` | `/addworld -Tdiku` | like `/addlp` (DikuMUD-style games) |
| `/addtelnet` | `/addworld -Ttelnet` | answers `login:` and `password:` prompts |

## Examples

```
/addtiny Cave bob swordfish cave.example.org 4201
/adddiku Dragon dragon.example.org 3000
/addtelnet Library library.example.org 23
/echo $[world_info("Library", "type")]
```

The last line prints `telnet`.

## Details

* `%lp` matters for games that end prompts without a newline: with it on, the client shows the unfinished line as a prompt. See [[Prompts]].
* A `telnet` world also turns local echo back on after you answer a password prompt.
* Each shortcut is a one-line library macro that passes its arguments to `/addworld` unchanged, so it returns what `/addworld` returns.

## Compatibility

TinyFugue-compatible.

## See also

[[/addworld]], [[/telnet]], [[/connect]], [[Worlds]], [[Prompts]]
