package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tokensOf(text string, start float64) []Token {
	var out []Token

	for i, w := range Normalize(text) {
		out = append(out, Token{Text: w, Time: start + float64(i)})
	}

	return out
}

func TestNormalize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{name: "case and punctuation", input: "Ну, Привет!", expected: []string{wordWell, "привет"}},
		{name: "yo", input: "Ещё всё", expected: []string{"еще", "все"}},
		{name: "hyphens and dashes", input: "кто-то — онлайн-тренировка", expected: []string{"кто", "то", "онлайн", "тренировка"}},
		{name: "digits stay", input: "3 подхода по 10", expected: []string{"3", "подхода", "по", "10"}},
		{name: "a mark of a mat", input: "бл*н", expected: []string{"бл", "н"}},
		{name: "empty", input: " ... ", expected: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, Normalize(tt.input))
		})
	}
}

func TestSimilarity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		a, b     string
		expected float64
	}{
		{name: "same", a: "кот", b: "кот", expected: 1},
		{name: "one letter less", a: "травму", b: "травм", expected: 1 - 1.0/6},
		{name: "nothing in common", a: "да", b: "он", expected: 0},
		{name: "both empty", expected: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, Similarity(tt.a, tt.b), 1e-9)
		})
	}
}

func TestCompare(t *testing.T) {
	t.Parallel()

	joints := []float64{2.2, 10}

	tests := []struct {
		name          string
		intended      string
		heard         string
		heardStart    float64
		expectedMatch float64
		expected      []RetranscribeDiff
	}{
		{name: "the same", intended: "раз два три", heard: "Раз, два, три.", expectedMatch: 1, expected: []RetranscribeDiff{}},
		{
			name: "a word lost at a joint", intended: "раз два три четыре", heard: "раз два четыре", expectedMatch: 0.75,
			expected: []RetranscribeDiff{{ReelTime: 2, NearJoint: new(2.2), Intended: wordThree, Kind: MissingDiffKind}},
		},
		{
			name: "a cut word", intended: "сделай упражнение правильно", heard: "сделай упражне правильно", expectedMatch: 0.667,
			expected: []RetranscribeDiff{{ReelTime: 1, Intended: "упражнение", Heard: "упражне", Kind: ChangedDiffKind}},
		},
		{
			name: "a tail of a cut phrase", intended: oneTwo, heard: "раз два ну", heardStart: 8.5, expectedMatch: 1,
			expected: []RetranscribeDiff{{ReelTime: 10.5, NearJoint: new(10.0), Heard: wordWell, Kind: ExtraDiffKind}},
		},
		{name: "nothing heard", intended: wordOne, expectedMatch: 0, expected: []RetranscribeDiff{
			{ReelTime: 0, Intended: wordOne, Kind: MissingDiffKind},
		}},
		{name: "nothing at all", expectedMatch: 1, expected: []RetranscribeDiff{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Compare(tokensOf(tt.intended, 0), tokensOf(tt.heard, tt.heardStart), joints)

			require.NotNil(t, got)
			assert.InDelta(t, tt.expectedMatch, got.Match, 1e-9)
			assert.Equal(t, tt.expected, got.Diffs)
			assert.Equal(t, joinTokens(tokensOf(tt.intended, 0)), got.Intended)
		})
	}
}

func TestNearJoint(t *testing.T) {
	t.Parallel()

	joints := []float64{1, 3, 3.4}

	tests := []struct {
		name     string
		at       float64
		expected *float64
	}{
		{name: "at the reach", at: 1.5, expected: new(1.0)},
		{name: "the nearest of two", at: 3.3, expected: new(3.4)},
		{name: "too far", at: 2.2},
		{name: "before the first", at: 0.6, expected: new(1.0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, NearJoint(joints, tt.at, NearJointReach))
		})
	}
}
