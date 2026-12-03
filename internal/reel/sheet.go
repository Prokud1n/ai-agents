package reel

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
)

// A contact sheet of reel frames (W1.3): FrameWidth×FrameHeight frames in a grid with sheetGap between them and around,
// at most MaxSheetWidth wide.
const (
	FrameWidth    = 360
	FrameHeight   = 640
	MaxSheetWidth = 2400
	sheetGap      = 8
	// sheetBackground and missingFrame are the grays of the gaps and of a frame that could not be taken.
	sheetBackground = 24
	missingFrame    = 64
	rgbBytes        = 3
	opaque          = 255
)

// sheetLayout is the grid of a sheet: cols × rows cells; Width and Height in pixels.
type sheetLayout struct {
	Cols, Rows    int
	Width, Height int
}

// MaxColumns is how many frames fit across a sheet.
func MaxColumns() int {
	return (MaxSheetWidth - sheetGap) / (FrameWidth + sheetGap)
}

// layoutSheet places n frames in at most cols columns (no more than fit across a sheet, no more than n).
func layoutSheet(n, cols int) sheetLayout {
	cols = min(max(cols, 1), MaxColumns(), max(n, 1))
	rows := max((n+cols-1)/cols, 1)

	return sheetLayout{
		Cols: cols, Rows: rows,
		Width:  sheetGap + cols*(FrameWidth+sheetGap),
		Height: sheetGap + rows*(FrameHeight+sheetGap),
	}
}

// cell is the top left corner of the frame i.
func (l sheetLayout) cell(i int) image.Point {
	col, row := i%l.Cols, i/l.Cols

	return image.Point{X: sheetGap + col*(FrameWidth+sheetGap), Y: sheetGap + row*(FrameHeight+sheetGap)}
}

// composeSheet draws the frames (RGB24 FrameWidth×FrameHeight; nil — a gray cell) into a sheet of the layout.
func composeSheet(frames [][]byte, l sheetLayout) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, l.Width, l.Height))
	fill(img, img.Bounds(), sheetBackground)

	for i, f := range frames {
		at := l.cell(i)
		r := image.Rect(at.X, at.Y, at.X+FrameWidth, at.Y+FrameHeight)

		if len(f) < FrameWidth*FrameHeight*rgbBytes {
			fill(img, r, missingFrame)

			continue
		}

		for y := range FrameHeight {
			row := f[y*FrameWidth*rgbBytes : (y+1)*FrameWidth*rgbBytes]
			for x := range FrameWidth {
				px := row[x*rgbBytes : (x+1)*rgbBytes]
				img.SetRGBA(at.X+x, at.Y+y, color.RGBA{R: px[0], G: px[1], B: px[2], A: opaque})
			}
		}
	}

	return img
}

func fill(img *image.RGBA, r image.Rectangle, gray uint8) {
	c := color.RGBA{R: gray, G: gray, B: gray, A: opaque}

	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// savePNG writes the image to path atomically.
func savePNG(path string, img image.Image) error {
	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		return fmt.Errorf("failed to encode %s: %w", filepath.Base(path), err)
	}

	return writeAtomic(path, buf.Bytes())
}
