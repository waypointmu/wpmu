// SPDX-License-Identifier: GPL-3.0-or-later

package client

// gmcpplus_pix.go chooses how a GMCP+ screen that is art is drawn: in sub-cell pixels
// (internal/gpcell/pix.go), with the block characters this terminal's font has.
//
//	gmcpplus_pixels        auto (default), off, quadrant, sextant or octant
//
//	gmcpplus_ink           auto (default), font or exact: whether block characters fill the cell
//
// Apple Terminal takes them from SF Mono, which leaves the top of each cell bare (font); auto
// says so there. Terminals that draw blocks themselves fill the cell (exact).
//
// auto takes octants where the terminal detection says they are drawn (/set glyphs does not
// override this setting), sextants on terminals known to have them, and quadrants and eighths
// everywhere else, Apple Terminal among them. It needs UTF-8 and 256 colours or 24-bit colour.

import (
	"os"

	"github.com/waypointmu/wpmu/internal/cellpix"
	"github.com/waypointmu/wpmu/internal/gpcell"
)

// gpPixels is the connection's pixel renderer as this terminal and the setting want it; nil: off.
func (c *Client) gpPixels(v *gpView) *gpcell.Pixels {
	var tier cellpix.Tier
	switch c.gpVar("gmcpplus_pixels") {
	case "off", "0", "no", "false":
		v.pix = nil
		return nil
	case "quadrant":
		tier = cellpix.Quadrant
	case "sextant":
		tier = cellpix.Sextant
	case "octant":
		tier = cellpix.Octant
	default:
		switch {
		case !c.term.on:
		case c.term.caps.Glyphs.Octants:
			tier = cellpix.Octant
		case sextantTerminal(os.Getenv):
			tier = cellpix.Sextant
		}
	}
	if v.pix == nil {
		v.pix = &gpcell.Pixels{}
	}
	v.pix.Tier = tier
	switch c.gpVar("gmcpplus_ink") {
	case "font":
		v.pix.FontInk = true
	case "exact":
		v.pix.FontInk = false
	default:
		v.pix.FontInk = c.term.on && os.Getenv("TERM_PROGRAM") == "Apple_Terminal"
	}
	if cell := c.term.caps.Cell; cell.PxW > 0 && cell.PxH > 0 {
		v.pix.CellAspect = float64(cell.PxH) / float64(cell.PxW)
	} else if v.pix.FontInk {
		v.pix.CellAspect = 2444.0 / 1266 // SF Mono's line and advance
	}
	return v.pix
}
