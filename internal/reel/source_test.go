package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

func levelsOf(values ...float64) *ffmpeg.Levels {
	return &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: values}
}

func repeated(value float64, n int) []float64 {
	out := make([]float64, 0, n)
	for range n {
		out = append(out, value)
	}

	return out
}

func TestNewLevels(t *testing.T) {
	t.Parallel()

	speech := append(repeated(-60, 100), repeated(-20.123456, 100)...)

	tests := []struct {
		name     string
		input    *ffmpeg.Levels
		expected *Levels
	}{
		{
			name:  "speech over silence",
			input: levelsOf(speech...),
			// The threshold: SpeechBelowLoud under the loud speech; the ending — the rough cut's threshold, 40 % of
			// the way from the floor to the loud speech.
			expected: &Levels{
				Window: ffmpeg.LevelWindow, DB: append(repeated(-60, 100), repeated(-20.12, 100)...),
				Floor: -60, Loud: -20.12, Threshold: -41.12, Ending: -44.05, Contrast: true,
			},
		},
		{
			name:  "no contrast",
			input: levelsOf(repeated(-30, 50)...),
			expected: &Levels{
				Window: ffmpeg.LevelWindow, DB: repeated(-30, 50), Floor: -30, Loud: -30,
			},
		},
		{
			name:     "no windows",
			input:    levelsOf(),
			expected: &Levels{Window: ffmpeg.LevelWindow, DB: []float64{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := NewLevels(tt.input)

			assert.Equal(t, tt.expected, got)
			assert.Equal(t, &ffmpeg.Levels{Window: got.Window, DB: got.DB}, got.FFmpeg())
		})
	}
}

func TestNewSource(t *testing.T) {
	t.Parallel()

	phone := ffmpeg.MediaInfo{
		Duration: 12.5, HasVideo: true, HasAudio: true,
		AvgFrameRate: ffmpeg.Rational{Num: 30000, Den: 1001}, RealFrameRate: ffmpeg.Rational{Num: 30, Den: 1},
		ColorTransfer: "arib-std-b67", Width: 1920, Height: 1080, Rotation: 90,
	}

	tests := []struct {
		name     string
		info     func(m *ffmpeg.MediaInfo)
		luma     *ffmpeg.Luma
		expected *Source
	}{
		{
			name: "rotated HDR phone video",
			info: func(*ffmpeg.MediaInfo) {},
			luma: &ffmpeg.Luma{Mean: 100.04, Top: 80, Bottom: 120.06},
			expected: &Source{
				Width: 1920, Height: 1080, DisplayAspect: 0.5625, Rotation: 90, FPS: "30000/1001", Duration: 12.5,
				HDR: true, HasAudio: true, Luma: &Luma{Mean: 100, Top: 80, Bottom: 120.1},
			},
		},
		{
			name: "real frame rate when the average is unknown, no luma",
			info: func(m *ffmpeg.MediaInfo) {
				m.AvgFrameRate, m.ColorTransfer, m.Rotation, m.HasAudio = ffmpeg.Rational{}, "", 0, false
			},
			expected: &Source{Width: 1920, Height: 1080, DisplayAspect: 1.7778, FPS: fps30, Duration: 12.5},
		},
		{
			name: "no frame rate",
			info: func(m *ffmpeg.MediaInfo) {
				m.AvgFrameRate, m.RealFrameRate, m.Width, m.Height = ffmpeg.Rational{}, ffmpeg.Rational{}, 0, 0
			},
			expected: &Source{Rotation: 90, Duration: 12.5, HDR: true, HasAudio: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info := phone
			tt.info(&info)

			assert.Equal(t, tt.expected, NewSource(&info, tt.luma))
		})
	}
}

func TestQuietWords(t *testing.T) {
	t.Parallel()

	// The room at -80, the loud speech at -20: the threshold of reel render is -41.
	db := repeated(-80, 400)
	for i := 100; i < 300; i++ {
		db[i] = -20
	}

	for i := 320; i < 340; i++ {
		db[i] = -40 // a word said quietly: 1 dB over the threshold
	}

	levels := NewLevels(levelsOf(db...))
	transcript := spokenTranscript([2]float64{1.0, 1.5}, [2]float64{3.2, 3.4}, [2]float64{3.7, 3.8}, [2]float64{3.9, 3.9})
	words := []TimelineWord{{ID: w0}, {ID: idW1}, {ID: idW1}, {ID: w2}, {ID: w3}}

	assert.Equal(t, []string{idW1, w2}, quietWords(levels, transcript, words),
		"each once, a word in the room too, not a word without a time")
	assert.Empty(t, quietWords(&Levels{}, transcript, words), "no contrast")
}
