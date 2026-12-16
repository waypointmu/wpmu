// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strconv"
	"strings"

	"github.com/waypointmu/wpmu/internal/layout"
)

// image.go: pictures in a Surface (the map on a terminal that shows images). A picture is on the
// terminal only while every cell under it is the surface's own: an overlay, a selection or
// anything else drawn there takes it down and the cells show what is under it. While it is up
// its cells are kept blank, so the cell diff never writes into it.

// SurfaceImage is one picture over a rectangle of a Surface's grid.
type SurfaceImage struct {
	X, Y, W, H int
	Key        string        // changes whenever the picture does
	Draw       func() string // the sequence that draws it with the cursor on its top left cell
	Drop       string        // the sequence that takes it down; "" when writing over the cells does
}

type shownImage struct {
	x, y, w, h int // on the terminal
	key        string
	drop       string
	draw       func() string
}

// placeImages picks the surface's pictures that nothing covers in the composed frame and blanks
// their cells in g.
func (u *UI) placeImages(g *grid) []shownImage {
	sf := u.surface()
	if sf == nil || len(sf.Images) == 0 {
		return nil
	}
	var out []shownImage
next:
	for _, im := range sf.Images {
		if im.X < 0 || im.Y < 0 || im.W < 1 || im.H < 1 || im.X+im.W > sf.Grid.W || im.Y+im.H > sf.Grid.H {
			continue
		}
		top := u.row(im.Y)
		for j := range im.H {
			if u.row(im.Y+j) != top+j {
				continue next
			}
			for i := range im.W {
				if g.cells[(top+j)*u.W+im.X+i] != sf.Grid.At(im.X+i, im.Y+j) {
					continue next
				}
			}
		}
		out = append(out, shownImage{x: im.X, y: top, w: im.W, h: im.H, key: im.Key, drop: im.Drop, draw: im.Draw})
	}
	for _, s := range out {
		for j := range s.h {
			for i := range s.w {
				g.cells[(s.y+j)*u.W+s.x+i] = layout.Cell{R: ' '}
			}
		}
	}
	return out
}

// dropImages forgets every picture on the terminal, before the screen is cleared.
func (u *UI) dropImages(b *strings.Builder) {
	for _, s := range u.images {
		b.WriteString(s.drop)
	}
	u.images = nil
}

// retireImages takes down the pictures that are not in the new frame where they were, and makes
// the cell diff write their cells again (which is what erases a sixel or an iTerm2 image).
func (u *UI) retireImages(b *strings.Builder, now []shownImage) {
	kept := u.images[:0]
next:
	for _, s := range u.images {
		for _, n := range now {
			if n.x == s.x && n.y == s.y && n.w == s.w && n.h == s.h {
				kept = append(kept, s)
				continue next
			}
		}
		b.WriteString(s.drop)
		for j := range s.h {
			for i := range s.w {
				if x, y := s.x+i, s.y+j; x < u.shW && y < u.shH {
					u.shadow[y*u.shW+x] = layout.Cell{R: -1}
				}
			}
		}
	}
	u.images = kept
}

// drawImages writes the pictures that are new or changed.
func (u *UI) drawImages(b *strings.Builder, now []shownImage) {
next:
	for _, n := range now {
		at := -1
		for k, s := range u.images {
			if n.x == s.x && n.y == s.y && n.w == s.w && n.h == s.h {
				if s.key == n.key {
					continue next
				}
				at = k
			}
		}
		seq := n.draw()
		if seq == "" {
			continue
		}
		if at >= 0 {
			b.WriteString(u.images[at].drop)
			u.images[at] = n
		} else {
			u.images = append(u.images, n)
		}
		b.WriteString("\x1b[" + strconv.Itoa(n.y+1) + ";" + strconv.Itoa(n.x+1) + "H" + seq)
	}
}
