package ffmpeg

import (
	"math"
)

const (
	// zoomAnchorY is the point of the frame that stays in place when it is zoomed in: the middle across, 40 % of the
	// height down — the face of a talking head, above the middle of a vertical frame.
	zoomAnchorY = 0.4
	// zoomEpsilon: segment edges in seconds without a known frame rate; a frame is never this short.
	zoomEpsilon = 1e-3
	half        = 0.5
)

// zoomWindow is the part of the width×height frame shown zoomed in: of its aspect (1080×1920 → 990×1760 at 1.09),
// with even sizes and position (4:2:0 chroma), its fixed point the middle across and zoomAnchorY down.
func zoomWindow(width, height int, factor float64) (w, h, x, y int) {
	w = 2 * int(math.Round(float64(width)/factor/2))
	h = 2 * int(math.Round(float64(w)*float64(height)/float64(width)/2))
	x = 2 * ((width - w) / 2 / 2)
	y = 2 * int(math.Round(float64(height-h)*zoomAnchorY/2))

	return w, h, x, y
}
