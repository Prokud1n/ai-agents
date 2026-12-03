package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

func TestNewTranscript(t *testing.T) {
	t.Parallel()

	loudness := &ffmpeg.Loudness{Integrated: -20, TruePeak: -3}
	src := &transcription.Result{
		Language: "ru",
		Duration: 6,
		Text:     "Раз два. Три.",
		Segments: []transcription.Segment{{Start: 0, End: 2, Text: "Раз два."}, {Start: 3, End: 4, Text: "Три."}},
		Words: []transcription.Word{
			{Word: "Раз", Start: 0.1, End: 0.5},
			// Starts in the first segment, its middle (2.1) is in none.
			{Word: "два", Start: 1.8, End: 2.4},
			// Starts before the second segment, its middle (3.1) is in it.
			{Word: "Три", Start: 2.9, End: 3.3},
			{Word: "четыре", Start: 5, End: 5.5},
		},
		Loudness: loudness,
	}

	got := NewTranscript(src)

	assert.Equal(t, []Word{
		{ID: "w0", Word: "Раз", Start: 0.1, End: 0.5, Segment: 0},
		{ID: "w1", Word: "два", Start: 1.8, End: 2.4, Segment: NoSegment},
		{ID: "w2", Word: "Три", Start: 2.9, End: 3.3, Segment: 1},
		{ID: "w3", Word: "четыре", Start: 5, End: 5.5, Segment: NoSegment},
	}, got.Words)
	assert.Equal(t, src.Segments, got.Segments)
	assert.Equal(t, "ru", got.Language)
	assert.InDelta(t, 6.0, got.Duration, 1e-9)
	assert.Equal(t, src.Text, got.Text)
	assert.Same(t, loudness, got.Loudness)

	assert.Equal(t, src, got.Result(), "the result without the ids is the source")
	assert.Equal(t, map[string]int{"w0": 0, "w1": 1, "w2": 2, "w3": 3}, got.Index())
}

func TestNewTranscriptEmpty(t *testing.T) {
	t.Parallel()

	got := NewTranscript(&transcription.Result{Segments: []transcription.Segment{}, Words: []transcription.Word{}})

	require.NotNil(t, got.Words)
	assert.Empty(t, got.Words)
	assert.NotNil(t, got.Segments, "[] in JSON, not null")
}

func TestWordIndex(t *testing.T) {
	t.Parallel()

	tr := testTranscript()

	tests := []struct {
		name     string
		input    string
		expected int
		ok       bool
	}{
		{name: "first", input: "w0", expected: 0, ok: true},
		{name: "last", input: "w39", expected: 39, ok: true},
		{name: "past the end", input: "w40"},
		{name: "negative", input: "w-1"},
		{name: "leading zero", input: "w01"},
		{name: "no prefix", input: "12"},
		{name: "other prefix", input: "x1"},
		{name: "prefix only", input: "w"},
		{name: "empty", input: ""},
		{name: "plus sign", input: "w+1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := tr.WordIndex(tt.input)

			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestWordID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "w0", WordID(0))
	assert.Equal(t, "w812", WordID(812))
}
