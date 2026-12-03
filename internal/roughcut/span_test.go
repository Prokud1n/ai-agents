package roughcut

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

func TestCutSpan(t *testing.T) {
	t.Parallel()

	// Four words; the sound of w0 goes on 0.1 s after its end (eaten by Whisper), w1 and w2 are 1 s apart.
	words := []transcription.Word{
		{Word: "один", Start: 1.0, End: 1.4}, {Word: "два", Start: 1.6, End: 2.0},
		{Word: "три", Start: 3.0, End: 3.4}, {Word: "четыре", Start: 3.5, End: 3.9},
	}
	sound := soundOf(5, [3]float64{1.0, 1.5, testSpeech}, [3]float64{1.6, 2.0, testSpeech},
		[3]float64{3.0, 3.4, testSpeech}, [3]float64{3.5, 3.9, testSpeech})

	tests := []struct {
		name     string
		from, to int
		levels   *ffmpeg.Levels
		expected []Interval
	}{
		{
			name: "by the sound: the pause compressed, the edges at the sound", from: 1, to: 3, levels: sound,
			// w1 starts where the sound of w0 ends (1.5), not in it; the pause 2.0–3.0 is cut down to a breath.
			expected: []Interval{{Start: 1.5, End: 2.1}, {Start: 2.933, End: 4.067}},
		},
		{
			name: "by the margins without levels", from: 1, to: 3,
			expected: []Interval{{Start: 1.467, End: 2.167}, {Start: 2.867, End: 4.067}},
		},
		{name: "out of the words", from: 2, to: 9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := CutSpan(&SpanData{
				Words: words, From: tt.from, To: tt.to, Levels: tt.levels, Duration: 5, FrameRate: testFPS, MaxPause: 0.3,
			})

			assert.Len(t, got, len(tt.expected))

			for i, iv := range got {
				assert.InDelta(t, tt.expected[i].Start, iv.Start, 1e-3, "start %d", i)
				assert.InDelta(t, tt.expected[i].End, iv.End, 1e-3, "end %d", i)
				assert.InDelta(t, 0, math.Mod(math.Round(iv.Start*testFPS*1e3), 1e3), 1, "on the frame grid")
			}
		})
	}
}
