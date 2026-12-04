package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

func TestFitGrade(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		light  *sourceLight
		check  func(t *testing.T, g *ffmpeg.Grade, graded ffmpeg.Luma)
		preset bool
	}{
		{
			// The source of the live run: a light wall over a darker bottom; the trainer's reel is 78 / 124 / 94.
			name: "a light top: the top darker than the bottom, the mean as the trainer's", light: &sourceLight{
				luma: ffmpeg.Luma{Mean: 126.3, Top: 153, Bottom: 96}, thirds: true,
			},
			check: func(t *testing.T, g *ffmpeg.Grade, graded ffmpeg.Luma) {
				t.Helper()
				assert.LessOrEqual(t, graded.Top, graded.Bottom-topGap+0.5, "the top darker than the bottom")
				assert.InDelta(t, 78, graded.Top, 6)
				assert.InDelta(t, 94, graded.Bottom, 8)
				assert.InDelta(t, reelLevel, graded.Mean, 3)
				assert.Less(t, g.Exposure, 0.0)
				assert.LessOrEqual(t, g.Top, maxFittedTop)
			},
		},
		{
			name: "a flat grey: the curve and the shadow", light: &sourceLight{
				luma: ffmpeg.Luma{Mean: 130, Top: 130, Bottom: 130}, thirds: true,
			},
			check: func(t *testing.T, _ *ffmpeg.Grade, graded ffmpeg.Luma) {
				t.Helper()
				assert.LessOrEqual(t, graded.Mean, reelLevel+0.5)
				assert.GreaterOrEqual(t, graded.Mean, reelFloor-0.5)
				assert.Less(t, graded.Top, graded.Bottom)
			},
		},
		{
			name: "a dark source: the warmth only", light: &sourceLight{
				luma: ffmpeg.Luma{Mean: 95, Top: 100, Bottom: 90}, thirds: true,
			},
			check: func(t *testing.T, g *ffmpeg.Grade, _ ffmpeg.Luma) {
				t.Helper()
				assert.Equal(t, ffmpeg.Grade{Warmth: renderWarmth}, *g)
			},
		},
		{
			name: "padded above and below: the shadow as set", light: &sourceLight{
				luma: ffmpeg.Luma{Mean: 126.3, Top: 153, Bottom: 96}, thirds: false,
			},
			check: func(t *testing.T, g *ffmpeg.Grade, _ ffmpeg.Luma) {
				t.Helper()
				assert.InDelta(t, gradeTop, g.Top, 1e-9)
			},
		},
		{name: "not measured: the preset", preset: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := fitGrade(tt.light, 0)
			assert.Equal(t, renderWarmth, g.Warmth)

			if tt.preset {
				assert.Equal(t, ffmpeg.Grade{Exposure: presetExposure, Warmth: renderWarmth, Top: gradeTop}, *g)
				assert.Contains(t, gradeNote(g, tt.light, 0), "пресет")

				return
			}

			graded := g.Graded(tt.light.luma)
			tt.check(t, g, graded)
			assert.Contains(t, gradeNote(g, tt.light, 0), "Цвет кадра: экспозиция")
			t.Logf("%s: grade %+v, graded %.1f / %.1f / %.1f, note %s", tt.name, *g, graded.Top, graded.Middle(),
				graded.Bottom, gradeNote(g, tt.light, 0))
		})
	}
}

func TestLightOf(t *testing.T) {
	t.Parallel()

	assert.Nil(t, lightOf(nil, 0))
	assert.True(t, lightOf(&ffmpeg.Luma{Mean: 1}, 0).thirds, "unknown aspect: as tall as the frame")
	assert.True(t, lightOf(&ffmpeg.Luma{Mean: 1}, verticalAspect).thirds)
	assert.False(t, lightOf(&ffmpeg.Luma{Mean: 1}, 16.0/9).thirds, "a landscape source is padded")
}

// TestFitGradeZoom: the pieces shown closer (the hook at 1.3) get a shadow of their own by the zoom window (as the
// product's T3.30): closer, the upper third shows less of the light wall, the frame's shadow leaves their top as light
// as their bottom.
func TestFitGradeZoom(t *testing.T) {
	t.Parallel()

	const zoomTopGap = 10.0

	light := &sourceLight{thirds: true, luma: ffmpeg.Luma{
		Mean: 126.3, Top: 153, Bottom: 96, Zoomed: &ffmpeg.Luma{Mean: 122, Top: 130, Bottom: 104},
	}}

	g := fitGrade(light, 0.5)
	require.NotNil(t, g.ZoomTop, "a shadow of the zoomed pieces")

	plain, closer := g.Graded(light.luma), g.Zoomed().Graded(*light.luma.Zoomed)
	// The criterion of the product (10): the exposure for the mean of the whole reel takes a little of topGap.
	assert.LessOrEqual(t, closer.Top, closer.Bottom-zoomTopGap, "the zoomed pieces: the top darker than the bottom")
	assert.LessOrEqual(t, plain.Top, plain.Bottom-zoomTopGap, "the plain pieces too")
	assert.GreaterOrEqual(t, closer.Mean, plain.Mean-maxZoomedDrop-0.5, "the light does not jump at the joints")
	assert.InDelta(t, reelLevel, light.reel(g, 0.5).Mean, 3)

	note := gradeNote(g, light, 0.5)
	assert.Contains(t, note, "зум на 50% рилса: без зума верх/низ")
	t.Logf("grade %+v, zoomed top %.2f: %s", *g, *g.ZoomTop, note)

	assert.Nil(t, fitGrade(light, 0).ZoomTop, "no zoomed pieces: one shadow")

	unmeasured := &sourceLight{thirds: true, luma: ffmpeg.Luma{Mean: 126.3, Top: 153, Bottom: 96}}
	assert.Nil(t, fitGrade(unmeasured, 0.5).ZoomTop, "the window not measured: the frame's shadow")
	assert.Contains(t, gradeNote(fitGrade(unmeasured, 0.5), unmeasured, 0.5), "окно зума не измерено")
}

func TestFramingZoom(t *testing.T) {
	t.Parallel()

	share, zoom := framingZoom([]ffmpeg.FrameSpan{
		{Start: 0, End: 2, Zoom: 1}, {Start: 2, End: 4, Zoom: 1.3}, {Start: 4, End: 5, Zoom: 1.52}, {Start: 5, End: 10, Zoom: 1},
	})
	assert.InDelta(t, 0.3, share, 1e-9)
	assert.InDelta(t, 1.3, zoom, 1e-9, "the most used scale")

	share, zoom = framingZoom([]ffmpeg.FrameSpan{{Start: 0, End: 2, Zoom: 1}})
	assert.Zero(t, share)
	assert.InDelta(t, noZoom, zoom, 1e-9)
}
