---
title: The width the game is told (NAWS)
topics: NAWS, naws, wrap, wrapsize, screen width, window size, the width the game is told, game width, columns, wrap width, +who width
section: Scripting language
order: 182
---
# The width the game is told (NAWS)

A game that asked for the telnet NAWS option is told how wide your screen is, so it can format its own output (a `+who` table, a
banner, a map) to fit. **`%wrapsize` is the width it is told, while `%wrap` is on.** Without a `wrapsize` the game is told the
window's own width.

| You do | The game is told |
|--------|------------------|
| nothing (`%wrapsize` is 0, or the width the client sets for itself) | the width of the window or pane, as before |
| `/wrap 80` or `/set wrapsize=80` | 80 columns; `/wrap N` also turns `%wrap` on |
| `/set wrap=off` or `/wrap off` | the window's width again: with no wrapping there is no wrap width |
| `/set wrap=on` | `%wrapsize` again |
| `/set emulation=raw` | the window's width: a raw terminal is not wrapped by the client |
| the window or pane is resized | the same rule, with the new width and height |

The height is always the window's. A change of `%wrap` or `%wrapsize` tells the game at once (TinyFugue does the same: `ch_wrap`
re-sends the size to every world). Attached to a relay, a width you set replaces the width `%squatter_naws` would have picked from the
attached panes, for every world on the relay, until you clear it; with none set the panes decide.
<!-- tui -->
The panes' part is described in [[Attaching to a headless wpmu]].
<!-- end -->
On the relay's own terminal `%wrapsize` follows the terminal width less one by itself; setting it back to that number is the same as not
setting it.

See also: [[Screen, paging and scrolling]] (wrapping on screen), [[Setting shortcuts]] (`/wrap`), [[Special variables]].
