---
title: Immersive game screens
topics: immersive, gmcpplus, gmcp+, gmcp+ screens, gmcpplus_pixels, gmcpplus_ink, pixel screens
section: Layouts and graphics
order: 40
only: tui
---
# Immersive game screens

A game that speaks GMCP+ can offer graphical screens: a helm, a map, a console. wpmu draws them in the terminal in sub-cell pixels (block characters with two colours a cell), with the game's text in the frame. The WaypointMU Client draws the same screens with real graphics.

## When wpmu draws pixels

* the terminal shows UTF-8 and 256 or 24-bit colour;
* there is room: about 116 x 28 cells for a screen with art, 100 x 28 for one without;
* the text keeps the size you set.

On a smaller terminal, or without colour, wpmu uses the character version of the layout the game also offers, so nothing is lost, only the pictures. Words are always written as terminal characters, never painted, so they stay readable and a screen reader or `/recall` sees them.

## Settings

| variable | values | meaning |
|---|---|---|
| `gmcpplus_pixels` | `auto` (default), `off`, `quadrant`, `sextant`, `octant` | which block characters to draw with. `auto` picks the finest your terminal is known to draw and falls back to quadrants, which every terminal has. `off` always uses the character layout |
| `gmcpplus_ink` | `auto` (default), `font`, `exact` | whether block characters fill the whole cell. Apple Terminal's font leaves the top of each cell bare (`font`); most others fill it (`exact`). Change it only if the pictures show thin lines between rows |

Set them with `/set` in your startup file ([[Configuration and startup files]]).

## Widgets

`/widget` arranges the widgets a GMCP+ game offers: [[/widget]]. Panels you define yourself are in [[Panels and layouts]].

## Colour

wpmu uses 24-bit colour where the terminal reports it, else 256, 16 or none. Game colours that would be hard to read on your background are lightened toward `min_contrast`; see [[Windows and the status line]].
