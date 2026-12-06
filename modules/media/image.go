package media

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	_ "image/gif"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Images are processed in pure Go so the binary stays static (CGO_ENABLED=0).
// jpeg, png, bmp, gif and webp can be read; results are jpeg for jpeg input
// and png otherwise, since Go can't encode webp. avif and anything else are
// left as they are.

// maxImagePixels keeps a decompression bomb from exhausting memory: decoding
// holds every pixel, so larger images are not processed.
const maxImagePixels = 40_000_000

var errUnsupportedImage = errors.New("media: image can't be processed")

// decodeImage reads an image, checking its size from the header first. A
// JPEG is turned the way its EXIF orientation says, as browsers show it, so
// copies made from it (which carry no EXIF) aren't sideways.
func decodeImage(data []byte) (image.Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width*cfg.Height > maxImagePixels {
		return nil, "", errUnsupportedImage
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errUnsupportedImage
	}
	if format == "jpeg" {
		img = orient(img, imageOrientation(data))
	}
	return img, format, nil
}

// orient applies an EXIF orientation (2–8; anything else is upright).
func orient(src image.Image, orientation uint16) image.Image {
	if orientation < 2 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	in := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(in, in.Bounds(), src, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if orientation >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := range oh {
		for x := range ow {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], in.Pix[in.PixOffset(sx, sy):][:4])
		}
	}
	return out
}

// encodeImage writes img as jpeg when it came from a jpeg and png otherwise,
// with the extension and MIME type of the result.
func encodeImage(img image.Image, format string, quality int) ([]byte, string, string, error) {
	var out bytes.Buffer
	if format == "jpeg" {
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", "", err
		}
		return out.Bytes(), "jpg", "image/jpeg", nil
	}
	if err := png.Encode(&out, img); err != nil {
		return nil, "", "", err
	}
	return out.Bytes(), "png", "image/png", nil
}

// scaledWidth is the width fit gives a w×h image in box×box.
func scaledWidth(w, h, box int) int {
	if longest := max(w, h); longest > box {
		return max(1, w*box/longest)
	}
	return w
}

// fit scales img down to fit in box×box, keeping its proportions; a smaller
// image keeps its size. Animated gifs show their first frame.
func fit(img image.Image, box int) image.Image {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	w, h = scaledWidth(w, h, box), scaledWidth(h, w, box)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}
