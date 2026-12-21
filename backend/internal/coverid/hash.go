package coverid

import (
	"image"
	"math/bits"

	"github.com/disintegration/imaging"
)

// maxDistance is the largest number of differing bits (of 256)
// accepted as the same cover. Measured on 39 scans: matches
// differ by at most 48 bits, other covers by at least 99.
const maxDistance = 64

type hash [4]uint64

// differenceHash compares neighbouring brightness on a 16x16 grid.
func differenceHash(img image.Image) hash {
	small := imaging.Grayscale(imaging.Resize(img, 17, 16, imaging.Lanczos))

	var result hash

	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if small.NRGBAAt(x, y).R < small.NRGBAAt(x+1, y).R {
				bit := y*16 + x
				result[bit/64] |= 1 << (bit % 64)
			}
		}
	}

	return result
}

func (h hash) distance(other hash) int {
	total := 0

	for i := range h {
		total += bits.OnesCount64(h[i] ^ other[i])
	}

	return total
}

// coverHashes covers the usual scan variations: a white border
// and an unfolded cover with the front on the right.
func coverHashes(img image.Image) []hash {
	bounds := img.Bounds()
	views := []image.Image{img}

	if front := bounds.Dy() * 66 / 100; bounds.Dx()*100 > bounds.Dy()*115 {
		views = append(views, imaging.CropAnchor(
			img, front, bounds.Dy(), imaging.Right,
		))
	}

	var result []hash

	for _, view := range views {
		size := view.Bounds()
		result = append(result, differenceHash(view), differenceHash(
			imaging.CropCenter(view, size.Dx()*94/100, size.Dy()*94/100),
		))
	}

	return result
}
