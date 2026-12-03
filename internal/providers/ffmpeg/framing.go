package ffmpeg

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The framing of reel render (W1.2): the editor agent decides the scale of every piece of the reel, the scale under
// the hook and the black-and-white teaser; the graph only draws it.
const (
	// maxFramingZoom: the scale of a piece is at most this (cut.json: 1.0–1.6).
	maxFramingZoom = 1.6
	// zoomStep: scales are rounded to 0.05 before the graph is built, so 1.3 and 1.32 are one copy of the frame cropped
	// and scaled (each scale is a crop and a scale of every frame); 0.05 of a 1080 px frame is about 30 px.
	zoomStep = 20

	framingBaseLabel   = "fb"
	framingCropLabel   = "fc"
	framingZoomedLabel = "fz"
	framingStepLabel   = "fo"
)

// ErrInvalidFraming: the spans of Cut.Framing are out of order or overlap, one is empty, its zoom is outside 1..1.6,
// or the cut has a jump-cut Zoom too (the two would crop the frame twice).
var ErrInvalidFraming = errors.New("framing spans must be in order, not overlapping, with the zoom within 1..1.6")

// FrameSpan is a span of the reel [Start, End), seconds, shown at Zoom (1: the whole frame; 1.3: the middle 1/1.3 of
// it, the fixed point as Zoom's — the middle across, zoomAnchorY down), in black and white with Gray.
type FrameSpan struct {
	Start float64
	End   float64
	Zoom  float64
	Gray  bool
}

// validateFraming checks the spans before they reach the graph.
func validateFraming(spans []FrameSpan) error {
	prev := math.Inf(-1)

	for i, s := range spans {
		if math.IsNaN(s.Zoom) || s.Zoom < 1 || s.Zoom > maxFramingZoom || s.End <= s.Start || s.Start < prev-zoomEpsilon {
			return fmt.Errorf("span %d %.3f–%.3f at %.3f: %w", i, s.Start, s.End, s.Zoom, ErrInvalidFraming)
		}

		prev = s.End
	}

	return nil
}

// framingZoomGraph continues the chain of the fitted frame (width×height) with the scales of the spans: the frame is
// split into the plain copy and one copy per scale used (cropped to its window — zoomWindow — and scaled back), and
// each scaled copy is laid over the frames of its spans (overlay with enable), one after another. Empty when every
// span is at 1. Only the 1080×1920 frame is cropped, as zoomGraph does.
func framingZoomGraph(spans []FrameSpan, rate Rational, width, height int) string {
	zooms := framingZooms(spans)
	if len(zooms) == 0 {
		return ""
	}

	size := strconv.Itoa(width) + ":" + strconv.Itoa(height)

	var b strings.Builder

	b.WriteString(",format=" + videoPixFmt + ",split=" + strconv.Itoa(len(zooms)+1) + "[" + framingBaseLabel + "]")

	for i := range zooms {
		b.WriteString("[" + framingCropLabel + strconv.Itoa(i) + "]")
	}

	for i, z := range zooms {
		w, h, x, y := zoomWindow(width, height, z)
		k := strconv.Itoa(i)
		fmt.Fprintf(&b, ";[%s%s]crop=%d:%d:%d:%d,scale=%s[%s%s]", framingCropLabel, k, w, h, x, y, size,
			framingZoomedLabel, k)
	}

	under := framingBaseLabel

	for i, z := range zooms {
		k := strconv.Itoa(i)
		b.WriteString(";[" + under + "][" + framingZoomedLabel + k + "]overlay=x=0:y=0:enable='" +
			spansEnable(spans, rate, func(s FrameSpan) bool { return roundZoom(s.Zoom) == z }) + "'")

		if i < len(zooms)-1 {
			under = framingStepLabel + k
			b.WriteString("[" + under + "]")
		}
	}

	return b.String()
}

// framingGrayGraph continues the chain with the black-and-white spans (hue s=0 over their frames); empty without one.
func framingGrayGraph(spans []FrameSpan, rate Rational) string {
	if !slices.ContainsFunc(spans, func(s FrameSpan) bool { return s.Gray }) {
		return ""
	}

	return ",hue=s=0:enable='" + spansEnable(spans, rate, func(s FrameSpan) bool { return s.Gray }) + "'"
}

// framingZooms are the scales above 1 the spans use, rounded to zoomStep, in the order of their first use.
func framingZooms(spans []FrameSpan) []float64 {
	var zooms []float64

	for _, s := range spans {
		if z := roundZoom(s.Zoom); z > 1 && !slices.Contains(zooms, z) {
			zooms = append(zooms, z)
		}
	}

	return zooms
}

func roundZoom(zoom float64) float64 {
	return math.Round(zoom*zoomStep) / zoomStep
}

// spansEnable is the expression of the time of the reel within the spans that match (as zoomEnable: an edge half a
// frame before its frame); "0" when none does.
func spansEnable(spans []FrameSpan, rate Rational, match func(FrameSpan) bool) string {
	margin := zoomEpsilon
	if r := rate.Float(); r > 0 {
		margin = half / r
	}

	var terms []string

	for _, s := range spans {
		if match(s) {
			terms = append(terms, "gte(t,"+formatPrecise(s.Start-margin)+")*lt(t,"+formatPrecise(s.End-margin)+")")
		}
	}

	if len(terms) == 0 {
		return "0"
	}

	return strings.Join(terms, "+")
}
