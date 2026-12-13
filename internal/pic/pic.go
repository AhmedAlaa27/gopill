// Package pic decodes untrusted images (clipboard, screenshots, cover art) and scales them.
package pic

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // cover art
	_ "image/png"

	"golang.org/x/image/draw"
)

// maxSide caps each dimension: the header is read first, so a tiny file declaring a huge
// image is rejected before the decoder allocates for it.
const maxSide = 8192

// Decode decodes a PNG or JPEG of at most maxSide×maxSide pixels.
func Decode(b []byte) (image.Image, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if c.Width > maxSide || c.Height > maxSide {
		return nil, fmt.Errorf("pic: %dx%d is over %dx%d", c.Width, c.Height, maxSide, maxSide)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	return img, err
}

// Thumb scales img down to h px high, keeping its aspect; smaller images are returned as is.
func Thumb(img image.Image, h int) image.Image {
	b := img.Bounds()
	if b.Dy() <= h {
		return img
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*h/b.Dy()), h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
