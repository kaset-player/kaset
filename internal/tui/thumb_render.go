package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
)

// renderThumbnail renders a square preview for the requested terminal graphics protocol.
func renderThumbnail(source image.Image, mode string, cols, rows, cellWidth, cellHeight int) (string, error) {
	switch mode {
	case "symbols":
		return thumbSymbols(thumbSquare(source, cols, 2*rows)), nil
	case "kitty":
		return thumbKitty(thumbSquare(source, cols*cellWidth, rows*cellHeight), cols, rows)
	case "sixel":
		return thumbSixel(thumbSquare(source, cols*cellWidth, rows*cellHeight)), nil
	default:
		return "", nil
	}
}

func thumbSquare(source image.Image, width, height int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	b := source.Bounds()
	side := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	for y := range height {
		for x := range width {
			out.Set(x, y, source.At(x0+(2*x+1)*side/(2*width), y0+(2*y+1)*side/(2*height)))
		}
	}
	return out
}

func thumbSymbols(img *image.RGBA) string {
	var out strings.Builder
	for y := 0; y+1 < img.Bounds().Dy(); y += 2 {
		for x := range img.Bounds().Dx() {
			top, bottom := img.RGBAAt(x, y), img.RGBAAt(x, y+1)
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", top.R, top.G, top.B, bottom.R, bottom.G, bottom.B)
		}
		out.WriteString("\x1b[0m")
		if y+2 < img.Bounds().Dy() {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func thumbKitty(img *image.RGBA, cols, rows int) (string, error) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		return "", err
	}
	payload := base64.StdEncoding.EncodeToString(pngData.Bytes())
	var sequence strings.Builder
	params := fmt.Sprintf("a=T,f=100,i=1,q=2,C=1,c=%d,r=%d,", cols, rows)
	for len(payload) > 4096 {
		fmt.Fprintf(&sequence, "\x1b_G%sm=1;%s\x1b\\", params, payload[:4096])
		params = ""
		payload = payload[4096:]
	}
	fmt.Fprintf(&sequence, "\x1b_G%sm=0;%s\x1b\\", params, payload)
	return sequence.String(), nil
}

func thumbSixel(img *image.RGBA) string {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	var out strings.Builder
	fmt.Fprintf(&out, "\x1bP0;0;0q\"1;1;%d;%d", width, height)
	for i := range 64 {
		fmt.Fprintf(&out, "#%d;2;%d;%d;%d", i, (i>>4)*100/3, (i>>2&3)*100/3, (i&3)*100/3)
	}

	band := make([]byte, 64*width)
	for y := 0; y < height; y += 6 {
		clear(band)
		var used [64]bool
		for dy := range min(6, height-y) {
			for x := range width {
				pixel := img.RGBAAt(x, y+dy)
				i := int(pixel.R>>6)<<4 | int(pixel.G>>6)<<2 | int(pixel.B>>6)
				band[i*width+x] |= 1 << dy
				used[i] = true
			}
		}
		for i, active := range used {
			if !active {
				continue
			}
			fmt.Fprintf(&out, "#%d", i)
			for _, mask := range band[i*width : (i+1)*width] {
				out.WriteByte('?' + mask)
			}
			out.WriteByte('$')
		}
		if y+6 < height {
			out.WriteByte('-')
		}
	}
	out.WriteString("\x1b\\")
	return out.String()
}
