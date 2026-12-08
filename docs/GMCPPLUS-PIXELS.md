# GMCP+ screens in sub-cell pixels

## What a package has to declare

Nothing new: no format or specification change. A view's graphical layout is listed for terminals too,
after the desktop's entry, in the package's `gmcp.json`:

    {"file":"layouts/helm.layout.json","requires":["graphical","layout","widgets"]},
    {"file":"layouts/helm.layout.json","requires":["cell","ansi256","widgets"]},
    {"file":"layouts/helm-cell.layout.json","requires":["cell","widgets"]},

The terminal draws it in pixels when:

- the chosen layout's screen has `art` (a `.mudart` with SVG layers); a layout without art is drawn in
  characters as before;
- the terminal shows UTF-8 and 256 or 24-bit colour;
- the room for the screen is at least 116 x 32 cells;
- the text keeps the player's size where the layout puts its textport.

## How it is drawn

The art is fitted to the room as on the desktop (stretched by at most 18%). Anchored parts sit at their
boxes, to the pixel. Where the player's text size asks for more rows than the textport has, the parts above
and below it are squeezed (to 62% at the least; 56% while a script has raised the text).

- Shapes: painted by `internal/svgpix` at 4 x 8 pixels a cell. Supported: `path rect circle ellipse line
  polyline polygon g`, linear and radial gradients, fill rules, strokes, opacity, transforms. Not supported:
  `image use clipPath mask filter style` (left out).
- Words: every `<text>` is written in the terminal's own characters at its place, never painted. Labels of
  repeated parts (contacts) are left out where they would pile up; a part whose id is `sel` or `selected`
  marks its row's label to be written first.
- Cells: `internal/cellpix.Convert` picks the block character and two colours. Replace it, or set
  `gpcell.Pixels.Convert`, to try another method. `gpcell.Pixels.Load` takes another form of art than SVG.
- Only what changed is painted again.

## Choosing the rasteriser

The painter is wpmu's own (about 900 lines, standard library only). `golang.org/x/image/vector` has no
even-odd rule, which the art uses; `srwiley/oksvg` follows references and gives no bounds on the work.
Package art is untrusted: size, elements, depth, path length and painting work are bounded, nothing outside
the document is read, and `FuzzDraw` covers it.
