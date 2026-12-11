// SPDX-License-Identifier: GPL-3.0-or-later

package client

// Raster pictures a package's compiled art names (an <image> in a .mudart SVG layer). The bytes come
// from the package's own files; the pixels are handed to the SVG painter, which never reads a file.

import (
	"bytes"
	"errors"
	"image"

	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes  = 8 << 20     // the largest picture a package may name, as read
	maxImagePixels = 4096 * 4096 // its largest decoded size
)

// image reads a picture of a presented package once (bounded; cached for the connection).
func (v *gpView) image(pkg, name string) (image.Image, error) {
	id := pkg + "\x00" + name
	if im, ok := v.imgs[id]; ok {
		return im, nil
	}
	if v.world == nil {
		return nil, errors.New("no package")
	}
	b, err := v.world.File(pkg, name)
	if err != nil {
		return nil, err
	}
	if len(b) > maxImageBytes {
		return nil, errors.New("picture too large")
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if bb := im.Bounds(); bb.Dx()*bb.Dy() > maxImagePixels {
		return nil, errors.New("picture too large")
	}
	if len(v.imgs) >= 512 {
		clear(v.imgs)
	}
	v.imgs[id] = im
	return im, nil
}
