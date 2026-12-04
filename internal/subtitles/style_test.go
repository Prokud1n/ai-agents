package subtitles

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAssColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "white", input: "#FFFFFF", expected: "&H00FFFFFF"},
		{name: "yellow is BGR", input: "#FFD400", expected: "&H0000D4FF"},
		{name: "lower case", input: "#ffd400", expected: "&H0000D4FF"},
		{name: "half transparent black", input: "#00000080", expected: "&H7F000000"},
		{name: "fully transparent", input: "#12345600", expected: "&HFF563412"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, assColor(tt.input))
		})
	}
}

func TestLineChars(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		modify   func(s *Style)
		expected int
	}{
		{name: "default limit", modify: func(*Style) {}, expected: 22},
		{name: "estimate: 800 px between margins, 56 px font, 0.5 em", modify: func(s *Style) { s.Layout.MaxLineChars = 0 }, expected: 28},
		{
			name:     "estimate for a larger font",
			modify:   func(s *Style) { s.Layout.MaxLineChars, s.Text.Size = 0, 80 },
			expected: 20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			style := PhraseStyle()
			tt.modify(&style)

			assert.Equal(t, tt.expected, style.lineChars())
		})
	}
}
