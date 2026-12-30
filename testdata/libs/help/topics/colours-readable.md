---
title: Colours and readable text
topics: min_contrast, contrast, readable colours, colour depth, true colour, theme
section: Using the client
order: 95
only: tui
---
# Colours and readable text

wpmu draws with the most colour your terminal has: 24-bit (true colour), 256, 16, or none (attributes only). It chooses from what the terminal reports; `/set color_depth=` and `/set theme=` override it ([[wpmu variables]]).

## Keeping game text readable

A game that writes in black or navy expects a light terminal, and you may have a dark one. wpmu lifts a text colour, keeping its hue, until it stands out from the background by `min_contrast`:

| `min_contrast` | effect |
|---|---|
| unset, `on` | 4.5, the usual accessibility standard for normal text |
| `3` | lifts less |
| `7` | lifts more |
| `off` | the game's colours are painted as sent |

```
/set min_contrast=7
/set theme=light
```

`theme=light` is for a light terminal that does not say so; wpmu otherwise measures against the background colour your terminal reports, or a dark one.

Only the screen changes. Logs, `/recall`, copied text and displays attached through a relay keep the colours the game sent. Block and braille picture characters are never changed, and neither is reversed text.
