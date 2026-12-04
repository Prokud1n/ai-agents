package ffmpeg

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFramingGraph(t *testing.T) {
	t.Parallel()

	rate := Rational{Num: 30, Den: 1}
	spans := []FrameSpan{
		{Start: 0, End: 2, Zoom: 1, Gray: true},
		{Start: 2, End: 4, Zoom: 1.5},
		{Start: 4, End: 6, Zoom: 1.3},
		{Start: 6, End: 8, Zoom: 1.52}, // rounded to 1.5: the same copy
	}

	zoom := framingZoomGraph(spans, rate, 1080, 1920)
	assert.Equal(t, ",format=yuv420p,split=3[fb][fc0][fc1]"+
		";[fc0]crop=720:1280:180:256,scale=1080:1920[fz0]"+
		";[fc1]crop=830:1476:124:178,scale=1080:1920[fz1]"+
		";[fb][fz0]overlay=x=0:y=0:enable='gte(t,1.983333)*lt(t,3.983333)+gte(t,5.983333)*lt(t,7.983333)'[fo0]"+
		";[fo0][fz1]overlay=x=0:y=0:enable='gte(t,3.983333)*lt(t,5.983333)'", zoom)

	assert.Equal(t, ",hue=s=0:enable='gte(t,-0.016667)*lt(t,1.983333)'", framingGrayGraph(spans, rate))
	assert.Empty(t, framingZoomGraph(spans[:1], rate, 1080, 1920), "no scale above 1")
	assert.Empty(t, framingGrayGraph(spans[1:], rate), "no black and white")
}

func TestFramingInCutGraph(t *testing.T) {
	t.Parallel()

	cut := &Cut{
		Segments: []Segment{{Start: 0, End: 4}},
		Options:  RenderOptions{FrameRate: Rational{Num: 30, Den: 1}},
		Grade:    &Grade{Warmth: 2},
		Framing:  []FrameSpan{{Start: 0, End: 1, Zoom: 1, Gray: true}, {Start: 1, End: 4, Zoom: 1.2}},
	}

	graph, err := cutPictureGraph(cut, 1080, 1920)
	require.NoError(t, err)

	zoomAt, gradeAt, grayAt := strings.Index(graph, "crop="), strings.Index(graph, "lutyuv"), strings.Index(graph, "hue=s=0")
	assert.Positive(t, zoomAt)
	assert.Less(t, zoomAt, gradeAt, "the scale before the grade")
	assert.Less(t, gradeAt, grayAt, "black and white after the warmth")

	// W2.2: a shadow of the top of its own over the spans shown closer.
	shaded := *cut
	shaded.Grade = &Grade{Warmth: 2, Top: 0.3, ZoomTop: new(0.5)}

	graph, err = cutPictureGraph(&shaded, 1080, 1920)
	require.NoError(t, err)
	assert.Contains(t, graph, ":enable='not(gte(t,0.983333)*lt(t,3.983333))'", "the frame's shadow off the zoomed span")
	assert.Contains(t, graph, ":enable='gte(t,0.983333)*lt(t,3.983333)'", "the zoomed pieces' shadow over it")

	tests := []struct {
		name    string
		framing []FrameSpan
		zoom    *Zoom
	}{
		{name: "too close", framing: []FrameSpan{{Start: 0, End: 1, Zoom: 1.7}}},
		{name: "empty span", framing: []FrameSpan{{Start: 1, End: 1, Zoom: 1}}},
		{name: "overlapping", framing: []FrameSpan{{Start: 0, End: 2, Zoom: 1}, {Start: 1, End: 3, Zoom: 1}}},
		{name: "with a jump-cut zoom", framing: []FrameSpan{{Start: 0, End: 1, Zoom: 1}}, zoom: &Zoom{Factor: 1.2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bad := *cut
			bad.Framing, bad.Zoom = tt.framing, tt.zoom

			_, err := cutPictureGraph(&bad, 1080, 1920)
			require.ErrorIs(t, err, ErrInvalidFraming)
		})
	}
}
