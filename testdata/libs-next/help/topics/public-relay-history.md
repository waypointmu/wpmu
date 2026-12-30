---
title: Relay history on a public relay
topics: relay_history_spill, relay_history_dir, relay_history_max_bytes, relay_history_total_bytes, relay_history_max_days, relay_history_upload, relay_history_checkpoint_seconds, relay_history_master_key_file, public relay history
section: Remote access
order: 96
only: tui
---
# Relay history on a public relay

A public relay keeps only a short tail of each signed-in player's game text in memory. These settings let it write the rest to disk, and send it on to the platform's data layer, so a window that comes back much later can read what it missed. This page is for the person who runs the relay. All of it is off until you turn it on.

## Settings

| variable | default | meaning |
|---|---|---|
| `relay_history_spill` | off | `on` writes signed-in players' game text to disk |
| `relay_history_dir` | `relay-history` in the data folder | where; the folder is made readable by the relay's user only |
| `relay_history_max_bytes` | 8 MiB | most kept for one session; the oldest goes first |
| `relay_history_total_bytes` | 512 MiB | most kept for all sessions together |
| `relay_history_max_days` | 7 | days a lost session, or text left from a relay that crashed, is kept (1 to 3650) |
| `relay_history_upload` | off | `on` sends the history on to the data layer; it needs the disk copy and a history map |
| `relay_history_checkpoint_seconds` | 30 | how often the text not yet sent is sent (1 to 86400) |
| `relay_history_master_key_file` | none | a file with a key that wraps the account keys |

Sizes take a unit such as `8M`; a size under 1 KiB is refused with a warning and the default is kept. `relay_history_upload` without `relay_history_spill` prints a warning and sends nothing.

## What is written

* Only what the game sent, as text. Never what the player typed, never anything typed with echo off, and never a guest's game: guests have no history.
* It goes to files of about 1 MiB under the history folder, one folder per session, named by an id and not by the player's name. A file that fails its check is set aside and the session goes on; the text in it is a gap that reading skips over.
* The folder is held by one relay at a time: a second relay pointed at it refuses to turn the disk copy on.
* The game never waits for the disk. When the writer cannot keep up, the oldest waiting batch is dropped, not the game.

## Who can read it

Everything on disk and in the data layer is encrypted, one key for each account. That protects a stolen or copied disk and the database. It does not protect against whoever runs the relay: the relay makes and holds the keys, and gives the account's key to the player's own signed-in client so the client can read its copy from the data layer. `relay_history_master_key_file` wraps the file that holds the keys under a key you keep elsewhere (32 bytes, 64 hex digits, or base64 of 32 bytes); that guards the key file against a copy of the disk, not against you.

An account's key is kept as long as the account exists and is deleted, with its files, when the accounts map says the account is gone. An account that is only disabled keeps its history.

## Sending it on

With `relay_history_upload` on, every `relay_history_checkpoint_seconds`, and when a session ends, the text not yet sent is sealed and sent in chunks of up to 512 KiB through the map you declare for the history role (`/relaymap -w ... history ...`, [[/relaymap]]). The relay holds no database credentials: it makes the calls the map names.

* A chunk is sent again, with the same range, until it is stored, also after a crash, and a repeat is counted as done.
* A session that ended is sent to its last byte, then closed, and only then is its disk copy deleted. A session the relay lost in a crash is found when the relay next starts, and sent once from the disk copy.
* Refusals are not hidden: the data layer saying its copy is closed or history is not stored stops that session's upload; a full quota keeps the text and tries again after a wait; a chunk that is too big is cut in half; other errors are tried again, waiting longer each time up to five minutes. Each is counted and logged.

The web client reads the data layer's copy with the account's key. The WaypointMU Client will too, coming with the cloud services; it does not today.

## See also

[[Control on a public relay]], [[/relaymap]]
