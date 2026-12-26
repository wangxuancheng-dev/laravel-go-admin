package media

import (
	"context"
	"image"

	"golang.org/x/image/draw"
)

// AppIcon is a size×size PNG of a public image centred on white, for a phone's
// home screen. It is nil when the image is gone, private or can't be read.
func AppIcon(ctx context.Context, id int64, size int) ([]byte, error) {
	logo, _, err := loadStampLogo(ctx, id)
	if err != nil || logo == nil {
		return nil, err
	}
	icon, _, _, err := encodeImage(squareIcon(logo, size), "png", 0)
	return icon, err
}

// squareIcon fits img, enlarged if need be, in the middle 80% of a white square.
// White, since iOS paints the transparent parts of an icon black.
func squareIcon(img image.Image, size int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	b := img.Bounds()
	box, longest := size*8/10, max(b.Dx(), b.Dy())
	w, h := max(1, b.Dx()*box/longest), max(1, b.Dy()*box/longest)
	x, y := (size-w)/2, (size-h)/2
	draw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), img, b, draw.Over, nil)
	return dst
}
