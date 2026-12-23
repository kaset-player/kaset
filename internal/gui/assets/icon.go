// Package assets provides embedded procedural icons and placeholder artwork for kaset-gui.
package assets

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"

	"fyne.io/fyne/v2"
)

var (
	iconOnce  sync.Once
	iconBytes []byte
	coverOnce sync.Once
	coverImg  image.Image
)

// IconPNG returns a 64x64 PNG cassette icon encoded in memory.
func IconPNG() []byte {
	iconOnce.Do(func() {
		img := drawCassetteIcon(64)
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		iconBytes = buf.Bytes()
	})
	return iconBytes
}

// AppIcon returns the Fyne resource for the Kaset application icon.
func AppIcon() fyne.Resource {
	return fyne.NewStaticResource("kaset-gui.png", IconPNG())
}

// PlaceholderCover returns a neutral 96x96 placeholder cover image for tracks while thumbnails load.
func PlaceholderCover() image.Image {
	coverOnce.Do(func() {
		coverImg = drawCassetteIcon(96)
	})
	return coverImg
}

func drawCassetteIcon(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{R: 22, G: 30, B: 46, A: 255}
	accent := color.RGBA{R: 14, G: 165, B: 233, A: 255}
	inner := color.RGBA{R: 38, G: 52, B: 74, A: 255}
	reel := color.RGBA{R: 226, G: 232, B: 240, A: 255}

	pad := size / 10
	for y := pad; y < size-pad; y++ {
		for x := pad; x < size-pad; x++ {
			img.SetRGBA(x, y, bg)
		}
	}
	// Top accent stripe.
	stripeY0, stripeY1 := pad+size/10, pad+size/4
	for y := stripeY0; y < stripeY1; y++ {
		for x := pad + size/12; x < size-pad-size/12; x++ {
			img.SetRGBA(x, y, accent)
		}
	}
	// Tape window.
	winY0, winY1 := size*38/100, size*66/100
	winX0, winX1 := size*20/100, size*80/100
	for y := winY0; y < winY1; y++ {
		for x := winX0; x < winX1; x++ {
			img.SetRGBA(x, y, inner)
		}
	}
	// Two tape reels.
	r := size / 11
	drawCircle(img, size*34/100, (winY0+winY1)/2, r, reel)
	drawCircle(img, size*66/100, (winY0+winY1)/2, r, reel)
	return img
}

func drawCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	r2 := r * r
	inner2 := (r / 2) * (r / 2)
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			d2 := dx*dx + dy*dy
			if d2 <= r2 && d2 >= inner2 {
				img.SetRGBA(cx+dx, cy+dy, c)
			}
		}
	}
}
