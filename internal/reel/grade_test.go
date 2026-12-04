package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"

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

			g := fitGrade(tt.light)
			assert.Equal(t, renderWarmth, g.Warmth)

			if tt.preset {
				assert.Equal(t, ffmpeg.Grade{Exposure: presetExposure, Warmth: renderWarmth, Top: gradeTop}, *g)
				assert.Contains(t, gradeNote(g, tt.light), "пресет")

				return
			}

			graded := g.Graded(tt.light.luma)
			tt.check(t, g, graded)
			assert.Contains(t, gradeNote(g, tt.light), "Цвет кадра: экспозиция")
			t.Logf("%s: grade %+v, graded %.1f / %.1f / %.1f, note %s", tt.name, *g, graded.Top, graded.Middle(),
				graded.Bottom, gradeNote(g, tt.light))
		})
	}
}

func TestLightOf(t *testing.T) {
	t.Parallel()

	assert.Nil(t, lightOf(nil, 0))
	assert.True(t, lightOf(&Luma{Mean: 1}, 0).thirds, "unknown aspect: as tall as the frame")
	assert.True(t, lightOf(&Luma{Mean: 1}, verticalAspect).thirds)
	assert.False(t, lightOf(&Luma{Mean: 1}, 16.0/9).thirds, "a landscape source is padded")
}
