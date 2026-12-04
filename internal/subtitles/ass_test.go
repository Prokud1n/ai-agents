package subtitles

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEscapeText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "cyrillic as is", input: "Привет, ёжик!", expected: "Привет, ёжик!"},
		{name: "braces would start an override block", input: "{\\an7}жирный", expected: "\\{an7\\}жирный"},
		{name: "backslash escapes are dropped", input: "a\\Nb \\n \\h", expected: "aNb n h"},
		{name: "backslash before a brace", input: "\\{", expected: "\\{"},
		{name: "control characters become spaces", input: "a\nb\tc", expected: "a b c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, escapeText(tt.input))
		})
	}
}

func TestFormatTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    float64
		expected string
	}{
		{name: "zero", input: 0, expected: "0:00:00.00"},
		{name: "negative is zero", input: -1, expected: "0:00:00.00"},
		{name: "rounded to centiseconds", input: 1.236, expected: "0:00:01.24"},
		{name: "minutes", input: 125.5, expected: "0:02:05.50"},
		{name: "hours", input: 3725.01, expected: "1:02:05.01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, formatTime(tt.input))
		})
	}
}
