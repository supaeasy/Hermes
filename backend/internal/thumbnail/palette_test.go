package thumbnail

import (
	"image"
	"image/color"
	"testing"

	"github.com/disintegration/imaging"
)

// A damaged page can name colors its palette does not have. Without the
// patch in third_party/imaging this ends the whole server.
func TestDamagedPalette(t *testing.T) {
	img := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{color.Black})
	img.Pix[1] = 255

	if got := imaging.Clone(img); got.NRGBAAt(0, 0) != (color.NRGBA{A: 255}) || got.NRGBAAt(1, 0) != (color.NRGBA{}) {
		t.Fatalf("unexpected colors: %v", got.Pix)
	}
}
