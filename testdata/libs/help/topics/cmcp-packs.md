---
title: CMCP layout packs
topics: cmcp-packs, packs
section: Console protocol
order: 40
---
# CMCP layout packs

A game can describe its own console screens, or its own themes and sounds, in a **pack**: a small data file, not a program. The client shows a pack's screens like any built-in screen, and a pack cannot run code on your computer. Packs work the same way in both clients, because the engine they share fetches and checks them.

## How a pack arrives

The game announces a pack (its name, version and a checksum). The client then:

1. fetches it, either in pieces over the game connection or over HTTPS from the **game's own host**, or from a place you listed in `%cmcp_origins`; nowhere else;
2. checks its SHA-256 checksum and its size limits, and reads the whole file or rejects it;
3. keeps a copy in the `cmcp` folder of your data folder (`~/.wpmu/cmcp`), filed by the game's host and the checksum, so it is not fetched again;
4. shows its screens. Until a pack is usable, the built-in screen of the same console is shown, and a bad pack leaves the built-in screens and the session working.

A pack with an invalid signature is rejected and never offered to you. The keys that signed a pack are remembered the first time you see them (trust on first use), together with your answers.

Only a game running on your own computer may serve packs over plain HTTP, for development; every other game must use HTTPS.

## Consent

`%cmcp_pack_consent` decides whether you are asked. In the WaypointMU Client the same choice is **Accept interface packs from games** in Preferences, Game interfaces.

| value | meaning |
|---|---|
| `always` (default) | a pack or theme announced by the game's own address is taken without a question; one quiet line in the output says so. All the checks above still apply |
| `ask` | the first use of a pack asks you. Your answer is remembered per game and pack. A question belongs to the ship that announced the pack and is dropped when you hop to another ship |
| `never` | built-in screens only |

How you answer depends on the client:

* in wpmu the question is a line in the output and in the status line: **F5** allows, **F6** refuses, or type `/cmcp pack allow` or `/cmcp pack deny`;
* in the WaypointMU Client it is a dialog.

In wpmu, `/cmcp packs` lists the packs known for the world in front, their state and the cache; `/cmcp themes` does the same for themes ([[CMCP keys and commands]]).

## Notices

The top row of a console screen shows one short notice at a time: `Downloading ... theme pack`, replaced in place by `Downloaded ... theme pack`, then `Accepted interface pack ...`, and command errors and hints. Each stays a few seconds.

## See also

[[CMCP console protocol]], [[CMCP settings]], [[Security and permissions]].
