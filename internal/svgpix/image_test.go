// SPDX-License-Identifier: GPL-3.0-or-later

package svgpix

import (
	"image"
	"image/color"
	"testing"
)

// A raster <image> is painted into its box from the pixels the caller supplies (Options.Image);
// with no loader it is left out.
func TestImage(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			var c color.RGBA
			switch {
			case x < 2 && y < 2:
				c = color.RGBA{255, 0, 0, 255}
			case x >= 2 && y < 2:
				c = color.RGBA{0, 255, 0, 255}
			case x < 2:
				c = color.RGBA{0, 0, 255, 255}
			default:
				c = color.RGBA{255, 255, 255, 255}
			}
			src.Set(x, y, c)
		}
	}
	load := func(href string) (image.Image, error) {
		if href == "pic" {
			return src, nil
		}
		return nil, nil
	}
	body := `<image x="10" y="10" width="20" height="20" href="pic"/>`
	im := paintOn(t, body, Options{Image: load})
	red, green, blue, white := RGB{R: 255}, RGB{G: 255}, RGB{B: 255}, RGB{R: 255, G: 255, B: 255}
	if at(im, 11, 11) != red || at(im, 28, 11) != green || at(im, 11, 28) != blue || at(im, 28, 28) != white {
		t.Errorf("quadrants: tl=%v tr=%v bl=%v br=%v", at(im, 11, 11), at(im, 28, 11), at(im, 11, 28), at(im, 28, 28))
	}
	if at(im, 2, 2) != (RGB{}) {
		t.Errorf("painted outside its box: %v", at(im, 2, 2))
	}
	if im2 := paintOn(t, body, Options{}); at(im2, 20, 20) != (RGB{}) {
		t.Errorf("painted with no loader: %v", at(im2, 20, 20))
	}
}
