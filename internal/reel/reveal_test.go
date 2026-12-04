package reel

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// heardOf are the words of Whisper (separated by spaces) with the starts of their sound.
func heardOf(words string, at ...float64) []heardWord {
	fields := strings.Fields(words)
	out := make([]heardWord, 0, len(at))

	for len(fields) > 0 && len(at) > 0 {
		out = append(out, heardWord{text: fields[0], at: at[0]})
		fields, at = fields[1:], at[1:]
	}

	return out
}

func TestRevealTimes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		heard    []heardWord
		expected []float64
		uneven   bool
	}{
		{
			name: "a word a word", text: "раз два,\nтри", heard: heardOf("раз два три", 1, 1.4, 2.1),
			expected: []float64{1, 1.4, 2.1},
		},
		{
			name: "punctuation alone is not a word", text: "раз — два", heard: heardOf("раз два", 1, 1.6),
			expected: []float64{1, 1.6},
		},
		{
			name: "more words in the text: evenly over the sound", text: "10 000 шагов",
			heard: heardOf("10000 шагов", 2, 3), expected: []float64{2, 2.5, 3}, uneven: true,
		},
		{
			name: "fewer words in the text: evenly", text: "раз три", heard: heardOf("раз два три", 1, 1.5, 2.2),
			expected: []float64{1, 2.2}, uneven: true,
		},
		{name: "one word for two", text: "раз", heard: heardOf("раз два", 1, 2), expected: []float64{1}, uneven: true},
		{name: "no words", text: "—", heard: heardOf("ну", 1)},
		{
			name: "a hyphenated word of the text is two of Whisper", text: "про онлайн-занятия в парке.",
			heard:    heardOf("про онлайн занятия в парке", 1, 1.3, 1.7, 2.2, 2.4),
			expected: []float64{1, 1.3, 2.2, 2.4},
		},
		{
			name: "a hyphenated word of Whisper is two of the text", text: "где то там",
			heard:    heardOf("где-то там", 1, 1.5),
			expected: []float64{1, 1, 1.5},
		},
		{
			name: "two hyphenated words, one split by Whisper", text: "кто-то что-то скажет",
			heard:    heardOf("кто -то что-то скажет", 1, 1.2, 1.4, 1.9),
			expected: []float64{1, 1.4, 1.9},
		},
		{
			name: "«ё» and the case do not matter", text: "Всё-таки ЕЩЁ", heard: heardOf("все таки ещё", 1, 1.2, 1.5),
			expected: []float64{1, 1.5},
		},
		{
			name: "the part after the hyphen differs: evenly", text: "во-первых тут",
			heard: heardOf("во вторых тут", 1, 1.2, 1.6), expected: []float64{1, 1.6}, uneven: true,
		},
		{
			name: "another word, the same count of parts: evenly", text: "лес поле-луг",
			heard: heardOf("лес поле река", 1, 1.3, 1.6), expected: []float64{1, 1.6}, uneven: true,
		},
		{
			name: "a hyphen with other words is not a split: evenly", text: "сине-зелёный дом",
			heard: heardOf("синий зелёный дом", 1, 1.4, 2), expected: []float64{1, 2}, uneven: true,
		},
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
	require.Len(t, got, len(expected))

	for i, words := range got {
		at := make([]float64, 0, len(words))
		for _, w := range words {
			at = append(at, w.at)
		}

		assert.Equal(t, expected[i], at, "subtitle %d", i)
	}

	assert.Equal(t, transcript.Words[7].Word, got[1][0].text, "the words of Whisper")
	assert.Less(t, got[0][1].at, got[2][0].at, "the teaser first")
	assert.Less(t, got[1][0].at, got[1][1].at, "w7 before w0 in the reel")
}

func TestSubtitleRevealByWords(t *testing.T) {
	t.Parallel()

	// W2.2: the default (empty) is the phrase; the words only when cut.json says so.
	assert.False(t, DefaultSubtitleReveal.ByWords())
	assert.False(t, PhraseSubtitleReveal.ByWords())
	assert.True(t, WordsSubtitleReveal.ByWords())
}
