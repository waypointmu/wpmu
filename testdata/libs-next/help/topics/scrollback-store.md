---
title: Kept scrollback
topics: /scrollback, scrollback_store, scrollback_restore, scrollback_store_mb, buffer, persistent-scrollback
section: Using the client
order: 61
only: tui
---
# Kept scrollback

wpmu keeps every world's scrollback on disk as it was shown: colours (24-bit included), bold and the other
attributes, MXP and Pueblo links, hilites, and which lines were gagged. It survives `/restart`, a crash and,
when you want it, quitting and starting again. Paired devices and the WaypointMU Client get the same
history, links included, when they attach.

```
/scrollback                    what is kept, per world, and where
/scrollback status             the same
/scrollback clear [world|-all] forget the stored history
/scrollback export <world> <file> [format]
                               write a world's stored history to a file
```

`/scrollback clear` forgets the stored history of a world (by default the foreground one), or of every world with `-all`.
The export format is `text` (plain text, the default), `ansi` (with the colours and attributes), or JSON lines: one JSON record
per line, for other programs (`/scrollback export` alone prints the usage line with its name).

The screen is not changed by `/scrollback clear`; only the copy on disk is forgotten.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `scrollback_store` | on | record what each world shows |
| `scrollback_restore` | off (on with `--headless`) | fill a world's screen from the stored history when it is first opened |
| `scrollback_store_mb` | 256 | the most the stored history may take; the oldest lines go first |

Each world keeps its newest 20000 lines. A restored screen ends with a dim `--- restored N lines from ... ---`
line; what came after it is new.

## Privacy

What you type while the game has turned echo off (a password) is never stored, nor are pairing codes or other
text shown only to you. Gagged lines are stored, marked, and never drawn. The file is readable only by you:
`buffer/wpmu.sqlite` (`buffer/headless.sqlite` for `wpmu --headless`) in the data folder (~/.wpmu, or
%APPDATA%\WaypointMU on Windows; `$WPMU_HOME` overrides it).

Only one wpmu of each kind keeps history at a time: a second interactive wpmu says the buffer is in use and
runs without one. `wpmu --no-buffer` keeps nothing on disk.
