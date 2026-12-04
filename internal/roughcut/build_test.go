package roughcut

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Prokud1n/ai-agents/internal/transcription"
)

const timeEpsilon = 1e-6

func word(text string, start, end float64) transcription.Word {
	return transcription.Word{Word: text, Start: start, End: end}
}

func TestEffectiveSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		input          Settings
		expectedBefore float64
		expectedAfter  float64
	}{
		{name: "margins fit", input: Settings{MaxPause: 0.4, PadBefore: 0.08, PadAfter: 0.12}, expectedBefore: 0.08, expectedAfter: 0.12},
		{name: "margins scaled down", input: Settings{MaxPause: 0.1, PadBefore: 0.08, PadAfter: 0.12}, expectedBefore: 0.04, expectedAfter: 0.06},
		{name: "negative margins", input: Settings{MaxPause: 0.4, PadBefore: -1, PadAfter: -1}, expectedBefore: 0, expectedAfter: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := effectiveSettings(tt.input)

			assert.InDelta(t, tt.expectedBefore, got.PadBefore, timeEpsilon)
			assert.InDelta(t, tt.expectedAfter, got.PadAfter, timeEpsilon)
		})
	}
}
