package photos

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"

	// The decoders of the photos a shrink reads. WebP has none in the
	// standard library, so a WebP over MaxBytes stays refused.
	_ "image/gif"
	_ "image/png"
)

// A photo over MaxBytes is shrunk rather than refused: the catalogue holds
// photos of a few megabytes, such as a 1.4 MB PNG, and a module route answers
// at most 1 MiB. The shrunk copy is a JPEG on white at most previewSide on its
// longest side, which is ample for a tooltip or a material's page.

const (
	// previewSide is the longest side of a shrunk photo, in pixels.
	previewSide = 800
	// maxPixels refuses an image whose header claims more pixels than any
	// photo of a spool needs, so a small file cannot unpack into gigabytes.
	maxPixels = 40_000_000
	// DownloadMax is the largest download a shrink may start from.
	DownloadMax = 16 << 20
	// opaque is the largest value of a 16-bit colour channel.
	opaque = 0xffff
)

// errUndecodable reports a photo the standard library cannot read.
var errUndecodable = errors.New("photos: the photo cannot be decoded")

// shrink answers a JPEG of at most previewSide on its longest side and at
// most MaxBytes, drawn on white where the photo is clear.
func shrink(body []byte) ([]byte, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUndecodable, err)
	}

	if config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > maxPixels {
		return nil, fmt.Errorf("%w: %d × %d pixels", ErrTooLarge, config.Width, config.Height)
	}

	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUndecodable, err)
	}

	small := scale(src)

	// Lower the quality until the copy fits, which a photo of this size
	// does at the first step in practice.
	for _, quality := range []int{85, 75, 60} {
		var out bytes.Buffer
		if err = jpeg.Encode(&out, small, &jpeg.Options{Quality: quality}); err != nil {
			return nil, fmt.Errorf("encode the photo: %w", err)
		}

		if out.Len() <= MaxBytes {
			return out.Bytes(), nil
		}
	}

	return nil, ErrTooLarge
}

// scale draws src at most previewSide on its longest side over white. Each
// pixel is the average of the source pixels it covers.
func scale(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	ratio := min(float64(previewSide)/float64(max(w, h)), 1)
	dw, dh := max(1, int(float64(w)*ratio)), max(1, int(float64(h)*ratio))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))

	for y := range dh {
		y0, y1 := b.Min.Y+y*h/dh, b.Min.Y+(y+1)*h/dh
		y1 = max(y1, y0+1)

		for x := range dw {
			x0, x1 := b.Min.X+x*w/dw, b.Min.X+(x+1)*w/dw
			x1 = max(x1, x0+1)

			var r, g, bl, a, n uint64

			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}

			// Premultiplied colour plus white for what is clear. Each mean
			// is at most opaque, so it fits a channel.
			white := opaque*n - a
			dst.Set(x, y, color.RGBA64{
				R: channel((r + white) / n), G: channel((g + white) / n), B: channel((bl + white) / n), A: opaque,
			})
		}
	}

	return dst
}

// channel answers a 16-bit channel, held to its range.
func channel(v uint64) uint16 {
	return uint16(min(v, opaque))
}
