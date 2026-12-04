package reel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/plank: the full example of workflow/editor/cut.md (synthetic phrases) with realistic word times.
const exampleDir = "testdata/plank"

func TestValidateExample(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cut  func(c *Cut)
	}{
		{name: "hook", cut: func(*Cut) {}},
		{
			name: "teaser from the end with the subtitles of both parts",
			cut: func(c *Cut) {
				c.Opening = Opening{
					Variant: TeaserOpeningVariant,
					Teaser:  &Span{From: "w43", To: "w48"},
					Hook:    &Hook{Lines: []string{"3 ОШИБКИ В ПЛАНКЕ"}, Until: "w11", Animation: SelectBoxHookAnimation, Zoom: 1},
				}

				teaser := c.Subtitles[6]
				teaser.Part = TeaserSubtitlePart
				c.Subtitles = append([]Subtitle{teaser}, c.Subtitles...)
				c.Subtitles[7].Part = MainSubtitlePart
			},
		},
		{
			name: "the hook without lines, the topic right after it",
			cut: func(c *Cut) {
				c.Opening.Hook = &Hook{Lines: []string{}, Until: "w9", Animation: NoneHookAnimation, Zoom: 1.3}
				c.Titles = append([]Title{{Text: "3 ОШИБКИ\nВ ПЛАНКЕ", Kind: TopicTitleKind, At: "w10", Until: "w11"}},
					c.Titles...)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			transcript, err := Load[Transcript](filepath.Join(exampleDir, TranscriptFile))
			require.NoError(t, err)

			cut, err := LoadCut(filepath.Join(exampleDir, CutFile))
			require.NoError(t, err)

			tt.cut(cut)

			assert.Empty(t, Validate(cut, transcript))

			length := ReelLength(cut, transcript)
			assert.GreaterOrEqual(t, length, MinReelDuration)
			assert.LessOrEqual(t, length, MaxReelDuration)
		})
	}
}
