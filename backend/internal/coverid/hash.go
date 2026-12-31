package coverid

import (
	"image"
	"math/bits"

	"github.com/disintegration/imaging"
)

// maxDistance is the largest number of differing bits (of 256)
// accepted as the same cover. Among 4830 pairs of different
// covers the smallest distance was 92.
const maxDistance = 76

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

// nearest returns the smallest distance to a published cover.
func nearest(local []hash, published hash) int {
	result := 256

	for _, h := range local {
		result = min(result, h.distance(published))
	}

	return result
}

// fronts returns the image and, if it is wider than a page, the
// front cover at each of the given sides.
func fronts(img image.Image, sides ...imaging.Anchor) []image.Image {
	bounds := img.Bounds()
	views := []image.Image{img}

	if bounds.Dx()*100 > bounds.Dy()*115 {
		for _, side := range sides {
			views = append(views, imaging.CropAnchor(
				img, bounds.Dy()*66/100, bounds.Dy(), side,
			))
		}
	}

	return views
}

// publishedHashes also finds the front of fold-out covers, which
// is on the left.
func publishedHashes(img image.Image) []hash {
	var result []hash

	for _, view := range fronts(img, imaging.Right, imaging.Left) {
		result = append(result, differenceHash(view))
	}

	return result
}

// coverHashes covers the usual scan variations: a white border,
// a spine on the left and an unfolded cover with the front on
// the right.
func coverHashes(img image.Image) []hash {
	var result []hash

	for _, view := range fronts(img, imaging.Right) {
		size := view.Bounds()
		result = append(result, differenceHash(view), differenceHash(
			imaging.CropCenter(view, size.Dx()*94/100, size.Dy()*94/100),
		))

		for _, percent := range []int{97, 94} {
			result = append(result, differenceHash(imaging.CropAnchor(
				view, size.Dx()*percent/100, size.Dy(), imaging.Right,
			)))
		}
	}

	return result
}
