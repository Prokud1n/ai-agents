package subtitles

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCheckTopbar: a text of the top line is at most 40 printable characters without markup; empty is nothing drawn.
func TestCheckTopbar(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		text    string
		invalid bool
	}{
		{name: "the trainer's telegram", text: tgLeft},
		{name: "the speed", text: speedRight},
		{name: "empty", text: ""},
		{name: "cyrillic and an emoji", text: "телеграм: ана 🔥"},
		{name: "forty characters", text: strings.Repeat("a", 40)},
		{name: "too long", text: strings.Repeat("a", 41), invalid: true},
		{name: "ASS markup", text: "tg: {\\an7}", invalid: true},
		{name: "a backslash", text: "2x\\N", invalid: true},
		{name: "angle brackets", text: "<b>2x</b>", invalid: true},
		{name: "a line break", text: "2x\nREC", invalid: true},
		{name: "an invisible character", text: "2\u200bx", invalid: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckTopbar(tt.text)
			if tt.invalid {
				require.ErrorIs(t, err, ErrInvalidTopbar)

				return
			}

			require.NoError(t, err)
		})
	}
}
