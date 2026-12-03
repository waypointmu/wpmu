// SPDX-License-Identifier: GPL-3.0-or-later

package layout

// Depth is a panel's size across its edge on a w x h area, as Compute would give it: its -w or -h
// (columns for left and right, rows for top and bottom), else its content's natural size capped at
// 40% of the width or a third of the height. The window manager places gtf panels with it
// (waypointmu docs/design/19-window-management.md, section 5.2: gtf /panel layouts are proposals).
func (l *Layout) Depth(p *Panel, w, h int, r Resolver) int {
	bd := l.border(p)
	switch p.Dock {
	case DockLeft, DockRight:
		pw := p.W.resolve(w)
		if pw < 0 {
			l.measure(p, r, w)
			pw = min(p.cols+2*bd, w*40/100)
		}
		return pw
	}
	ph := p.H.resolve(h)
	if ph < 0 {
		l.measure(p, r, w-2*bd)
		ph = min(p.lines+2*bd, h/3)
	}
	return ph
}

// MinDepth is the smallest size a panel can be drawn at: its border and one cell.
func (l *Layout) MinDepth(p *Panel) int { return 2*l.border(p) + 1 }
