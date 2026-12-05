---
title: What remote clients see
topics: squatter-forwarding, squatter-output, squatter-local
section: Remote access
order: 50
only: tui
---
# What remote clients see

A remote client shows what the game sent, plus the lines you and it typed. It runs its own triggers and scripts on the game's text, so what this wpmu does for itself stays here: relay-local output stays local.

## Forwarded

* game text exactly as the game sent it, before your triggers run: a line your trigger gags still reaches the remote client, and your substitutions, highlights and added lines do not
* prompts, as the game sent them
* what you (or a remote) sent to the game, marked as an echo
* the session's state: connected, disconnected, GMCP and MSDP data

## Not forwarded

* what your triggers, hooks and scripts (TF, Lua, JavaScript) print, add to or make of a game line
* the output of a command a paired device typed (the typed line itself is echoed, so the device shows what it typed, but wpmu's answer, an error or the `/restart` plan for example, stays on this screen)
* wpmu's own messages and script errors (`% ...`, for example `% SQUAT: not supported by this client`)
* the output of commands you type here, including `/recall` (it carries its own `[hh:mm]` stamps, which would show twice next to the remote client's timestamps)
* notes about this terminal: the mouse, tmux, the clipboard, panel and screen keys, visual mode, the window's size
* none of the above is replayed to a client that attaches later either, nor after a restart from the stored scrollback

`/set squatter_local=on` is the opt-in that forwards your client's own text as well, as system lines (notes about this terminal still stay here). It is off by default, takes effect at once and disconnects nobody.

Everything `/squatter` and `/pair` print (state, fingerprint, device names) stays on this screen and is never put in a session's scrollback, which every paired device can replay. See [[Squatter settings]].
