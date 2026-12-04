package subtitles

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	tgLeft     = "tg: @ana_prokudina"
	speedRight = "2x"
)

// TestDefaultStyleIsTrainers: the built-in style is the trainer's own look (T3.20) and valid.
func TestDefaultStyleIsTrainers(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()

	assert.Equal(t, PhraseMode, style.Layout.Mode)
	assert.Equal(t, TextStyle{Font: regularFont, Size: 60, Color: white}, style.Text)
	assert.False(t, style.Vignette.Enabled)
	assert.Equal(t, peach, style.Hook.Color)
	assert.Equal(t, peach, style.Section.Color)
	assert.True(t, style.Topbar.Enabled)
}

// TestTopbarEvents: the top line draws the texts that pass the check, the right one in its size, a long one squeezed,
// fading out with the card; nothing in a style without it.
func TestTopbarEvents(t *testing.T) {
	t.Parallel()

	trainer, without := DefaultStyle(), DefaultStyle()
	without.Topbar.Enabled = false
	left := "Dialogue: 3,0:00:00.00,0:00:10.00,Topbar,,0,0,0,,{\\an4\\pos(60,286)\\q2}tg: @ana_prokudina\n"
	right := "Dialogue: 3,0:00:00.00,0:00:10.00,Topbar,,0,0,0,,{\\an6\\pos(1020,286)\\q2\\fs58}2x\n"

	tests := []struct {
		name     string
		branding Branding
		fadeOut  int
		style    *Style
		expected string
	}{
		{name: "both sides", branding: Branding{TopbarLeft: tgLeft, TopbarRight: speedRight}, style: &trainer, expected: left + right},
		{name: "the left only", branding: Branding{TopbarLeft: tgLeft}, style: &trainer, expected: left},
		{
			name: "markup is not drawn", branding: Branding{TopbarLeft: "tg: {\\an7}", TopbarRight: speedRight},
			style: &trainer, expected: right,
		},
		{
			name: "a long text is squeezed", branding: Branding{TopbarLeft: strings.Repeat("а", 40)}, style: &trainer,
			expected: "Dialogue: 3,0:00:00.00,0:00:10.00,Topbar,,0,0,0,,{\\an4\\pos(60,286)\\q2\\fscx57}" +
				strings.Repeat("а", 40) + "\n",
		},
		{
			name: "fades out with the card", branding: Branding{TopbarRight: speedRight}, fadeOut: 500, style: &trainer,
			expected: "Dialogue: 3,0:00:00.00,0:00:10.00,Topbar,,0,0,0,,{\\an6\\pos(1020,286)\\q2\\fs58\\fad(0,500)}2x\n",
		},
		{name: "a style without it", branding: Branding{TopbarLeft: tgLeft}, style: &without, expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, topbarEvents(&tt.branding, 10, tt.fadeOut, tt.style))
		})
	}
}
