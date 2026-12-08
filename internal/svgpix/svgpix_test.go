// SPDX-License-Identifier: GPL-3.0-or-later

package svgpix

import (
	"strings"
	"testing"
	"time"
)

func paintOn(t *testing.T, body string, o Options) *Image {
	t.Helper()
	d, err := Parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40">` + body + `</svg>`)
	if err != nil {
		t.Fatal(err)
	}
	im := NewImage(40, 40)
	if o.To == (Matrix{}) {
		o.To = Identity
	}
	d.Draw(im, o)
	return im
}

func at(im *Image, x, y int) RGB { return im.Pix[y*im.W+x] }

func TestShapes(t *testing.T) {
	red, green := RGB{R: 255}, RGB{G: 255}
	im := paintOn(t, `<rect x="0" y="0" width="20" height="20" fill="#f00"/><circle cx="30" cy="30" r="8" fill="#00ff00"/>`, Options{})
	if at(im, 5, 5) != red || at(im, 30, 30) != green || at(im, 30, 5) != (RGB{}) || at(im, 23, 23) != (RGB{}) {
		t.Error(at(im, 5, 5), at(im, 30, 30), at(im, 30, 5), at(im, 23, 23))
	}
	// even-odd leaves a hole where the non-zero rule would not
	holed := `<path d="M0 0H40V40H0Z M10 10H30V30H10Z" fill="red" fill-rule="evenodd"/>`
	if im = paintOn(t, holed, Options{}); at(im, 20, 20) != (RGB{}) || at(im, 5, 5) != red {
		t.Error("even-odd", at(im, 20, 20), at(im, 5, 5))
	}
	if im = paintOn(t, strings.Replace(holed, ` fill-rule="evenodd"`, "", 1), Options{}); at(im, 20, 20) != red {
		t.Error("non-zero", at(im, 20, 20))
	}
	// a stroke, a gradient, opacity, a transform and arcs
	im = paintOn(t, `<defs><linearGradient id="g"><stop offset="0" stop-color="#000"/><stop offset="1" stop-color="#fff"/></linearGradient></defs>`+
		`<rect width="40" height="10" fill="url(#g)"/><g transform="translate(0 20)" opacity="0.5"><line x1="0" y1="0" x2="40" y2="0" stroke="#f00" stroke-width="4"/></g>`+
		`<path d="M10 35 a5 5 0 1 1 10 0z" fill="#f00"/>`, Options{})
	if l, r := at(im, 2, 5), at(im, 37, 5); l.R > 40 || r.R < 215 {
		t.Error("gradient", l, r)
	}
	if v := at(im, 20, 20); v.R < 120 || v.R > 135 {
		t.Error("opacity", v)
	}
	if at(im, 15, 32) != red {
		t.Error("arc", at(im, 15, 32))
	}
}

func TestTextAndPlacement(t *testing.T) {
	var got []Text
	paintOn(t, `<g data-mudart="pos"><text x="10" y="20" font-size="8" text-anchor="middle" font-weight="600" fill="#fff">HI &amp; BYE</text></g>`,
		Options{To: Matrix{2, 0, 0, 2, 0, 0}, PlaceSet: true, Place: "translate(5 0)", Opacity: 1, Text: func(x Text) { got = append(got, x) }})
	if len(got) != 1 || got[0].S != "HI & BYE" || got[0].X != 30 || got[0].Y != 40 || got[0].Size != 16 || got[0].Anchor != 0 || !got[0].Bold {
		t.Errorf("%+v", got)
	}
}

// Nothing of a drawing reaches outside it, and what is not wanted is not drawn.
func TestUntrusted(t *testing.T) {
	im := paintOn(t, `<image href="http://example.org/x.png" width="40" height="40"/><script>alert(1)</script>`+
		`<foreignObject><rect width="40" height="40" fill="red"/></foreignObject><style>rect{fill:red}</style>`+
		`<use href="file:///etc/passwd#a"/><rect width="40" height="40" fill="url(http://example.org/g)"/>`, Options{})
	for _, p := range im.Pix {
		if p != (RGB{}) {
			t.Fatal("painted", p)
		}
	}
	for _, bad := range []string{
		"<svg>" + strings.Repeat("<g>", 100) + strings.Repeat("</g>", 100) + "</svg>",
		"<svg>" + strings.Repeat("<g/>", maxElements+1) + "</svg>",
		strings.Repeat(" ", MaxBytes+1),
		"<html/>",
		`<!DOCTYPE s [<!ENTITY a "x">]><svg><text>&a;</text></svg>`,
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %.60q", bad)
		}
	}
	// a path longer than the limit is cut there, and nothing more is taken
	d, err := Parse("<svg><path d='M0 0" + strings.Repeat(" 1 1", maxSegments+10) + "'/><path d='M0 0 1 1'/></svg>")
	if err != nil || len(d.root.kids[0].path) != maxSegments || len(d.root.kids[1].path) != 0 {
		t.Error("segments", err)
	}
	// huge and impossible numbers are held; the work of painting is bounded
	im = paintOn(t, strings.Repeat(`<rect x="-1e300" y="-1e300" width="1e308" height="1e308" fill="red"/>`, 500)+
		`<path d="M0 0 A 1e99 1e-99 0 0 0 5 5 C 1e400 2 3 4 5 6" stroke="red" stroke-width="1e50" fill="red"/>`, Options{})
	if im.Work < -4*40*40 {
		t.Error("work", im.Work)
	}
}

func FuzzDraw(f *testing.F) {
	for _, s := range []string{
		`<svg viewBox="0 0 10 10"><path d="M1 1L9 1C9 9 1 9 1 5Q2 2 3 3T4 4S5 5 6 6A3 4 20 1 0 8 8Z" fill="#abc" stroke="red" stroke-width="2"/></svg>`,
		`<svg><defs><radialGradient id="a" href="#a" gradientTransform="rotate(30)"/></defs><circle r="5" fill="url(#a)"/></svg>`,
		`<svg><g transform="matrix(1 2 3 4 5 6) scale(0)"><ellipse rx="3" ry="9"/><polygon points="0,0 5,5 0,5"/><text x="1">t<tspan>u</tspan></text></g></svg>`,
		`<svg><rect width="-1" height="NaN" rx="Inf"/><line x2="1e999"/></svg>`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := Parse(s)
		if err != nil {
			return
		}
		im := NewImage(32, 24)
		d.Draw(im, Options{To: Matrix{3, 0.5, -0.5, 2, -4, 1}, MinStroke: 1.4, Text: func(Text) {}})
		d.Draw(im, Options{To: Identity, PlaceSet: true, Place: s, Opacity: 0.5})
	})
}

// A drawing that asks for far too much is cut short, in bounded time.
func TestWorkIsBounded(t *testing.T) {
	d, err := Parse("<svg><path fill='red' d='M0 0" + strings.Repeat(" 5 2000 10 0", maxSegments/2) + "'/></svg>")
	if err != nil {
		t.Fatal(err)
	}
	im := NewImage(956, 488)
	start := time.Now()
	d.Draw(im, Options{To: Identity})
	if took := time.Since(start); took > time.Second {
		t.Error("took", took)
	}
}
