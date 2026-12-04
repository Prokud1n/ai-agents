package subtitles

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

const (
	repoFontsDir  = "../../assets/fonts"
	mainFont      = "Manrope Medium"
	accentFont    = "Fira Sans Extra Condensed ExtraBold"
	manropeMedium = "Manrope-Medium"
)

func TestShade(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		modify   func(s *Style)
		expected *ffmpeg.Shade
	}{
		{name: "top", modify: func(*Style) {}, expected: &ffmpeg.Shade{Height: 820, Plateau: 500, Alpha: 153}},
		{
			name:     "bottom",
			modify:   func(s *Style) { s.Layout.Position = BottomPosition },
			expected: &ffmpeg.Shade{Height: 1000, Plateau: 680, Alpha: 153, Bottom: true},
		},
		{name: "middle has none", modify: func(s *Style) { s.Layout.Position = MiddlePosition }},
		{name: "disabled", modify: func(s *Style) { s.Vignette.Enabled = false }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			style := PhraseStyle()
			tt.modify(&style)

			assert.Equal(t, tt.expected, shade(&style))
		})
	}
}

func TestFontFallbacks(t *testing.T) {
	t.Parallel()

	style := PhraseStyle()

	tests := []struct {
		name     string
		input    []ffmpeg.FontSelection
		shown    bool
		expected []string
	}{
		{
			name: "brand fonts found",
			input: []ffmpeg.FontSelection{
				{Family: mainFont, Weight: 700, Font: manropeMedium, PostScriptName: manropeMedium},
				{Family: accentFont, Weight: 400, Font: "FiraSansExtraCondensed-ExtraBold", PostScriptName: "FiraSansExtraCondensed-ExtraBold"},
			},
			shown:    true,
			expected: []string{},
		},
		{
			name: "system font instead of the brand one, reported once",
			input: []ffmpeg.FontSelection{
				{Family: mainFont, Weight: 700, Font: "/usr/share/fonts/Inter-Bold.otf", PostScriptName: "Inter-Bold"},
				{Family: mainFont, Weight: 700, Font: "/usr/share/fonts/Inter-Bold.otf", PostScriptName: "Inter-Bold"},
				{Family: "Arial", Weight: 400, Font: "/usr/share/fonts/DejaVuSans.ttf", PostScriptName: "DejaVuSans"},
			},
			shown:    true,
			expected: []string{"Manrope Medium -> /usr/share/fonts/Inter-Bold.otf"},
		},
		{
			name:     "brand font installed in the system is fine",
			input:    []ffmpeg.FontSelection{{Family: mainFont, Weight: 400, Font: "/usr/share/fonts/manrope/Manrope-Medium.ttf"}},
			shown:    true,
			expected: []string{},
		},
		{
			name:     "libass reported nothing while subtitles were shown",
			shown:    true,
			expected: []string{"Manrope Medium -> (libass reported no font)"},
		},
		{name: "nothing shown, nothing reported", expected: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, fontFallbacks(&style, tt.input, tt.shown))
		})
	}
}
