# GMCP+ screens in sub-cell pixels

## What a package has to declare

Nothing new: no format or specification change. A view's graphical layout is listed for terminals too,
after the desktop's entry, in the package's `gmcp.json`:

    {"file":"layouts/helm.layout.json","requires":["graphical","layout","widgets"]},
    {"file":"layouts/helm.layout.json","requires":["cell","ansi256","widgets"]},
    {"file":"layouts/helm-cell.layout.json","requires":["cell","widgets"]},

The terminal draws it in pixels when:

- the terminal shows UTF-8 and 256 or 24-bit colour;
- the room for the screen is at least 116 x 28 cells where the screen has `art` (a `.mudart` with SVG
  layers), 100 x 28 where it has none;
- the text keeps the player's size where the layout puts its textport.

## A drawing with no character art

A package's widget needs no character art for a terminal. Where characters would be drawn (a small terminal, a
widget's box) a drawing without `cells` is painted from its SVG layers, with what is anchored on it. A drawing
with `cells` keeps them there. A screen's own drawing still needs 116 x 28 to be painted.

A package gives a terminal something of its own with another layout in the list (`requires` is a minimum:
`ansi256`, `truecolor`; the most requirements win, the first of equals), with `audience: "client"` for one
client, or with `<when>` and `<variant>` inside a layout. A terminal with 16 colours or without UTF-8 gets the
layout and fallbacks for `ansi16`.

## Where the text goes

With `/set gmcpplus_textport=auto` a screen that has no textport has the text beside it, on the left, from
120 columns up, as on the desktop, where the screen still has room to be painted; else above or below.

## How it is drawn

The art is fitted to the room as on the desktop (stretched by at most 18%). Anchored parts sit at their
boxes, to the pixel; an anchored drawing fills its box. Where the player's text size asks for more rows than the textport has, the parts above
and below it are squeezed (to 62% at the least; 56% while a script has raised the text).

- Shapes: painted by `internal/svgpix` at 4 x 8 pixels a cell. Supported: `path rect circle ellipse line
  polyline polygon g`, linear and radial gradients, fill rules, strokes, opacity, transforms. Not supported:
  `image use clipPath mask filter style` (left out).
- Words: every `<text>` is written in the terminal's own characters at its place, never painted, and never
  wider than the part it belongs to: a button's or meter's caption is abbreviated, other text ends in an
  ellipsis. No word is written over the characters of a table or label.
- Repeated parts whose words stand in columns are a table: no row is left out. A long name is shortened; where
  there are fewer lines than rows the table is written in characters and scrolls.
- Repeated parts whose words stand at their own places are names on a picture (contacts). The chosen one (a
  part whose id ends in `sel`, or is `selected`) and the nearest (drawn last) are written, four in all; plain
  short names go on while they cover a tenth of the picture. The marks stand for the rest.
- Cells: `internal/cellpix.Convert` picks the block character and two colours. Replace it, or set
  `gpcell.Pixels.Convert`, to try another method. `gpcell.Pixels.Load` takes another form of art than SVG.
- Only what changed is painted again: each changed rectangle on its own, the layers of a drawing that
  did not move put back from a kept raster, and a cell whose pixels came out the same keeps its character.
- Drawings stand still while nobody can see the screen: the client in the background or stopped, a
  headless one, DevTools zoomed, or a tmux pane no tmux client has in sight (asked every few seconds).
  A window that only lost the focus still moves.

## A screen with no art

Its layout is painted as it flows, in the skin's colours: a panel with a frame behind lists, tables and
columns that begin with a heading; buttons, bars and gauges as shapes; drawings painted to the size of their
room. Columns may be 11 cells wide before they are stacked. Where a column is too short its rows of buttons
close up to one row; one that still does not fit scrolls, in characters, to what has the keyboard.

## Block characters that do not fill the cell

In SF Mono (Apple Terminal) the block characters span 1584 units above to 464 below the baseline of a line of
1950 + 494: the top 15 % of a cell is never inked and the half blocks divide at 57 %. With `FontInk` the shapes
are matched as the font draws them, and a cell of one colour is a space. `/set gmcpplus_ink=exact|font`
overrides what is assumed from `TERM_PROGRAM`.

## The cell choice, measured

Compared on 8 December 2026 with the OKLab solver of `plans/terminal-render` (its blurred OKLab error against
the desktop helm screenshot, SF ink model; lower is better):

| | its solver | this one |
|---|---|---|
| 240x62, 24 bit | 2.05 | 2.03 |
| 150x46, 24 bit | 2.35 | 2.47 |
| 240x62, 256 colours | 4.36 (190 ms) | 4.00 (33 ms) |
| 150x46, 256 colours | 4.71 (67 ms) | 4.28 (15 ms) |

So this one chooses the shape in sRGB and mixes each side's colour as linear light, and no more. Dithering is
not done.

## Choosing the rasteriser

The painter is wpmu's own (about 900 lines, standard library only). `golang.org/x/image/vector` has no
even-odd rule, which the art uses; `srwiley/oksvg` follows references and gives no bounds on the work.
Package art is untrusted: size, elements, depth, path length and painting work are bounded, nothing outside
the document is read, and `FuzzDraw` covers it.

## Time

Nothing may hold up typing:

- a composed drawing is kept for what it shows, and a layout measures a part once;
- the client shows the drawn frame again while nothing it depends on changed (typing among that);
- a frame has a budget (`gpcell.Budget`, 150 ms): past it drawings give way to their names and controls, and
  the player is told once; a drawing slow to compose stops moving;
- moving drawings never take more than about a fifth of the time.

`WPMU_PACK_DIR=<dir of .mudcpk> WPMU_SAMPLES=<game samples> go test -run TestPackFrameTimes -v ./internal/client`
times every view of a game's packages; `WPMU_SHOTS=<dir>` also writes a picture of each. On 8 December 2026 (22 views, three looks, 120x36 to 239x65): worst
frame 37 ms, worst keystroke 16 ms; before these measures 98 ms and 382 ms.

## Cost, measured

Scratch test game, Apple M-series, 8 December 2026. A frame is the whole of `gpcell.Draw`, the work a game
update causes at most.

| | 239x65 | 150x46 |
|---|---|---|
| first or resized frame | 9 ms | 6 ms |
| radar sweep frame (about 9 a second) | 1.9 ms | 1.6 ms |
| process CPU while the sweep turns | 6 % of one core | 5 % |
| written to the terminal while it turns | 20 KB/s | 11 KB/s |
