// SPDX-License-Identifier: GPL-3.0-or-later

package client

// Raster pictures a package's compiled art names (an <image> in a .mudart SVG layer). The bytes come
// from the package's own files; the pixels are handed to the SVG painter, which never reads a file.

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"strings"

	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes  = 8 << 20     // the largest picture a package may name, as read
	maxImagePixels = 4096 * 4096 // its largest decoded size
)

// image reads a picture of a presented package once (bounded; cached for the connection). A
// picture the art carries inline ("data:image/webp;base64,…") is decoded from that; anything else
// is a file of the package.
func (v *gpView) image(pkg, name string) (image.Image, error) {
	id := pkg + "\x00" + name
	if im, ok := v.imgs[id]; ok {
		return im, nil
	}
	var b []byte
	if inline := strings.HasPrefix(name, "data:"); inline {
		i := strings.IndexByte(name, ',')
		if i < 0 || !strings.HasSuffix(name[:i], ";base64") {
			return nil, errors.New("bad inline picture")
		}
		var err error
		if b, err = base64.StdEncoding.DecodeString(name[i+1:]); err != nil {
			return nil, err
		}
	} else {
		if v.world == nil {
			return nil, errors.New("no package")
		}
		var err error
		if b, err = v.world.File(pkg, name); err != nil {
			return nil, err
		}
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
