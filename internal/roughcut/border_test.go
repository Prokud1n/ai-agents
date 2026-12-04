package roughcut

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRemovedBorder (T3.30): where the sound of removed words stops on the side of a kept word. Whisper's edge stays
// when it is quiet next to it; a removed word sounding past its edge ends at the quiet stretch before the kept word
// (the closure of a stop inside it does not end it, a closure in the kept word's ending is not taken for the border),
// and with the sound unbroken at its quietest window, within the kept word's edge.
func TestRemovedBorder(t *testing.T) {
	t.Parallel()

	const dip = -35.0 // quieter than the speech, over the threshold of speech (-44)

	tests := []struct {
		name     string
		spans    [][3]float64
		edge     float64
		limit    float64
		d        float64
		expected float64
	}{
		{
			name:  "quiet next to Whisper's start: the start",
			spans: [][3]float64{{0.2, 1.0, testSpeech}, {1.15, 1.6, testSpeech}},
			edge:  1.15, limit: 1.0, d: backward, expected: 1.15,
		},
		{
			name:  "a removed word sounding 0.1 s before its start: its sound",
			spans: [][3]float64{{0.2, 1.0, testSpeech}, {1.05, 1.6, testSpeech}},
			edge:  1.15, limit: 1.0, d: backward, expected: 1.05,
		},
		{
			name:  "a removed word sounding 20 ms after its end: its sound",
			spans: [][3]float64{{1.2, 1.62, testSpeech}, {1.7, 2.3, testSpeech}},
			edge:  1.6, limit: 1.7, d: forward, expected: 1.62,
		},
		{
			name: "the closure of a stop inside the removed word does not end it",
			spans: [][3]float64{
				{1.2, 1.65, testSpeech}, {1.7, 1.75, testSpeech}, {1.9, 2.3, testSpeech},
			},
			edge: 1.6, limit: 1.95, d: forward, expected: 1.75,
		},
		{
			name:  "the sound unbroken: the quietest window",
			spans: [][3]float64{{0.2, 1.02, testSpeech}, {1.02, 1.03, dip}, {1.03, 1.6, testSpeech}},
			edge:  1.15, limit: 1.0, d: backward, expected: 1.025,
		},
		{
			// «раз» sounds 0.1 s longer than Whisper says (to 1.05, the closure of a stop at 0.95–1.01), the removed word
			// 40 ms after it: the quiet stretch nearest to the removed word, not the longer closure.
			name: "the kept word sounds 0.1 s longer, with a closure; the removed one 40 ms after it",
			spans: [][3]float64{
				{0.2, 0.95, testSpeech}, {1.01, 1.05, testSpeech}, {1.09, 1.6, testSpeech},
			},
			edge: 1.15, limit: 0.95, d: backward, expected: 1.09,
		},
		{
			name:  "the quietest window at the kept word: never past its edge",
			spans: [][3]float64{{0.2, 1.0, testSpeech}, {1.0, 1.01, dip}, {1.01, 1.6, testSpeech}},
			edge:  1.15, limit: 1.008, d: backward, expected: 1.008,
		},
		{
			name:  "the kept word overlaps the removed one: Whisper's edge",
			spans: [][3]float64{{0.2, 1.6, testSpeech}},
			edge:  1.15, limit: 1.2, d: backward, expected: 1.15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			levels := newSpeechLevels(soundOf(4, tt.spans...))
			require.NotNil(t, levels)

			assert.InDelta(t, tt.expected, levels.removedBorder(tt.edge, tt.limit, tt.d), 1e-6)
		})
	}
}
