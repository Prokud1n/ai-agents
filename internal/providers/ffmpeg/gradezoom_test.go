package ffmpeg

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The zoom of the worker (MEDIA_WORKER_ZOOM 30) and the gap of the top under the bottom it fits (mediaworker.topGap).
const (
	workerZoom = 1.3
	testTopGap = 13.0
)

// TestLumaZoomRect: the zoom window on the small frame of MeanLuma — the middle 1/1.3 across, its fixed point 40 %
// down (zoomWindow); none without a zoom.
func TestLumaZoomRect(t *testing.T) {
	t.Parallel()

	assert.Equal(t, &lumaRect{top: 10, bottom: 96, left: 7, right: 57}, lumaZoomRect(workerZoom))
	assert.Nil(t, lumaZoomRect(0), "no zoom")
	assert.Nil(t, lumaZoomRect(1), "no zoom")
}

// TestPlaneLuma: the thirds of the whole small frame (37 rows each) and of the zoom window (29 rows of its 86).
func TestPlaneLuma(t *testing.T) {
	t.Parallel()

	plane := make([]byte, lumaWidth*lumaHeight)
	for row := range lumaHeight {
		v := byte(row) // the row number: the means are the middles of the rows
		for col := range lumaWidth {
			plane[row*lumaWidth+col] = v
		}
	}

	frame := planeLuma(plane, lumaRect{bottom: lumaHeight, right: lumaWidth})
	assert.InDelta(t, 55.5, frame.Mean, 1e-9)
	assert.InDelta(t, 18, frame.Top, 1e-9, "rows 0–36")
	assert.InDelta(t, 93, frame.Bottom, 1e-9, "rows 75–111")

	zoomed := planeLuma(plane, *lumaZoomRect(workerZoom))
	assert.InDelta(t, 52.5, zoomed.Mean, 1e-9)
	assert.InDelta(t, 24, zoomed.Top, 1e-9, "rows 10–38")
	assert.InDelta(t, 81, zoomed.Bottom, 1e-9, "rows 67–95")
}

// TestGradeReel (T3.30): the estimate of the reel weighs the pieces with and without the zoom by their time; the zoomed
// ones are graded with their own shadow on the zoom window.
func TestGradeReel(t *testing.T) {
	t.Parallel()

	window := Luma{Mean: 134, Top: 172, Bottom: 90}
	luma := Luma{Mean: 130, Top: 153, Bottom: 105, Zoomed: &window}
	grade := &Grade{Warmth: 2, Top: 0.46, ZoomTop: new(0.63)}

	plain := grade.Graded(luma)
	zoomed := (&Grade{Warmth: 2, Top: 0.63}).Graded(window)

	assert.Equal(t, plain, grade.Reel(luma, 0), "nothing zoomed")
	assert.Equal(t, plain, grade.Reel(Luma{Mean: 130, Top: 153, Bottom: 105}, 0.5), "no window measured")
	assert.Equal(t, zoomed, grade.Reel(luma, 1), "all zoomed")

	halfway := grade.Reel(luma, 0.5)
	assert.InDelta(t, (plain.Top+zoomed.Top)/2, halfway.Top, 1e-9)
	assert.InDelta(t, (plain.Bottom+zoomed.Bottom)/2, halfway.Bottom, 1e-9)
	assert.InDelta(t, (plain.Mean+zoomed.Mean)/2, halfway.Mean, 1e-9)
	assert.LessOrEqual(t, halfway.Top, halfway.Bottom-testTopGap+0.5, "the top is darker than the bottom over the reel")

	assert.Equal(t, &Grade{Warmth: 2, Top: 0.63}, grade.Zoomed())
	assert.Equal(t, &Grade{Warmth: 2, Top: 0.46}, (&Grade{Warmth: 2, Top: 0.46}).Zoomed(), "ZoomTop nil: Top")
}
