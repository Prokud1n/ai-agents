package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRevealTimes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		heard    []float64
		expected []float64
		uneven   bool
	}{
		{
			name: "a word a word", text: "раз два,\nтри", heard: []float64{1, 1.4, 2.1},
			expected: []float64{1, 1.4, 2.1},
		},
		{
			name: "punctuation alone is not a word", text: "раз — два", heard: []float64{1, 1.6},
			expected: []float64{1, 1.6},
		},
		{
			name: "more words in the text: evenly over the sound", text: "10 000 шагов", heard: []float64{2, 3},
			expected: []float64{2, 2.5, 3}, uneven: true,
		},
		{
			name: "fewer words in the text: evenly", text: "раз три", heard: []float64{1, 1.5, 2.2},
			expected: []float64{1, 2.2}, uneven: true,
		},
		{name: "one word for two", text: "раз", heard: []float64{1, 2}, expected: []float64{1}, uneven: true},
		{name: "no words", text: "—", heard: []float64{1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			times, uneven := revealTimes(tt.text, tt.heard)

			require.Len(t, times, len(tt.expected))

			for i, e := range tt.expected {
				assert.InDelta(t, e, times[i], 1e-9, "word %d", i)
			}

			assert.Equal(t, tt.uneven, uneven)
		})
	}
}

// TestSubtitleHeard: the words of a subtitle are its words in the order of the reel within its part — across the
// joint of two segments, and the teaser's own times for the words it repeats.
func TestSubtitleHeard(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()
	l, err := buildLayout(&layoutData{
		cut: layoutCut(true), transcript: transcript, levels: spokenLevels(transcript), duration: transcript.Duration,
		rate: testRate,
	})
	require.NoError(t, err)

	cut := &Cut{Subtitles: []Subtitle{
		{Text: teaserText, From: w4, To: w5, Part: TeaserSubtitlePart},
		{Text: "через склейку", From: w7, To: w1},
		{Text: "те же слова", From: w4, To: w5},
	}}

	got := subtitleHeard(cut, transcript, l)

	expected := [][]float64{
		{l.teaser[4].heard, l.teaser[5].heard},
		{l.main[7].heard, l.main[0].heard, l.main[1].heard},
		{l.main[4].heard, l.main[5].heard},
	}
	assert.Equal(t, expected, got)
	assert.Less(t, got[0][1], got[2][0], "the teaser first")
	assert.Less(t, got[1][0], got[1][1], "w7 before w0 in the reel")
}
