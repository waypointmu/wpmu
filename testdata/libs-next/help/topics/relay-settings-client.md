---
title: Relay history and link compression
topics: relay history, history kept on this computer, relayCompression, relay compression, compress the link
section: Remote access
order: 90
only: gui
---
# Relay history and link compression

Two things the WaypointMU Client keeps for the relays it attaches to: the text of a relay tab on this computer, and whether it asks a relay to compress the link.

## History kept on this computer

What a relay tab shows is kept in a file in the client's data folder, so it is still there after you restart the client, or when the relay no longer has it. It is your file on your computer, readable only by you.

The **Relay history** window holds its settings:

| Setting | Default | Meaning |
|---|---|---|
| Keep relay history on this computer | on | off stops new lines being kept; it does not delete what is kept |
| Lines kept in memory per tab | 5000 | the window's scrollback; the file holds more |
| Most lines kept per tab | 20000 | the oldest are dropped past this |
| Most space per tab | 10 MiB | the oldest lines are dropped past this |
| Most space in all | 100 MiB | all tabs together |
| Keep for | 30 days | older lines are dropped; 0 keeps them until a space limit drops them |

Press **Save history settings** to apply them at once. **Clear history of this tab** and **Clear all history** delete what is kept; clearing all asks you to confirm.

If the history file is damaged, the client sets it aside under a new name, starts a new one and tells you.

## Your history on the account

The same window has a **My history** section for the games whose history is stored for your account (when you are signed in and the relay stores it). Kept history stays until you forget it; the rest expires.

## Compressing the link

By default the client does not ask relays to compress their link to it. The setting `relayCompression` in the client's settings file (`client.json` in the data folder) turns it on: the client then offers compression to every relay it attaches to. A relay that has it on (its `squatter_zlink` setting) packs each frame of 256 bytes or more; a relay that does not is unaffected. It costs a little processor for less traffic, so it helps most on a slow or metered connection. It is agreed when the link is made, so reconnect to a relay after changing it.

## See also

[[The World manager]]
