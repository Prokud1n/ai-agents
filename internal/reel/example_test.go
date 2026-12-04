package reel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/plank: the full example of workflow/editor/cut.md (synthetic phrases) with realistic word times.
const (
	exampleDir = "testdata/plank"
	topicText  = "3 ОШИБКИ\nВ ПЛАНКЕ"
)

func TestValidateExample(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cut     func(c *Cut)
		invalid string
	}{
		{name: "hook", cut: func(*Cut) {}},
		{
			// The hook after the teaser is the topic, word for word the phrase w4–w11: its subtitles may go.
			name: "teaser from the end with the subtitles of both parts",
			cut: func(c *Cut) {
				c.Opening = Opening{
					Variant: TeaserOpeningVariant,
					Teaser:  &Teaser{From: "w43", To: "w48", Zoom: 1.3},
					Hook: &Hook{
						Lines: []string{"3 ОШИБКИ В ПЛАНКЕ,", "КОТОРЫЕ ДЕЛАЮТ ПОЧТИ ВСЕ"}, Until: w11,
						Animation: SelectBoxHookAnimation, Zoom: 1,
					},
				}

				teaser := c.Subtitles[7]
				teaser.Part = TeaserSubtitlePart
				c.Subtitles = append([]Subtitle{teaser}, c.Subtitles[2:]...)
				c.Subtitles[6].Part = MainSubtitlePart
			},
		},
		{
			// The topic by its phrase (w4–w11 with the subtitles): a topic title would not stay 1.5 s before the first
			// section, and the section is never moved.
			name: "the hook without lines, the topic by its phrase",
			cut: func(c *Cut) {
				c.Opening.Hook = &Hook{Lines: []string{}, Until: w7, Animation: NoneHookAnimation, Zoom: 1.3}
			},
		},
		{
			// The trainer asked for no text with the teaser: no coloured hook, the topic by its phrase.
			name: "teaser without the coloured hook",
			cut: func(c *Cut) {
				c.Opening = Opening{
					Variant: TeaserOpeningVariant,
					Teaser:  &Teaser{From: "w43", To: "w48", Zoom: 1.3},
					Hook:    &Hook{Lines: []string{}, Until: w7, Animation: NoneHookAnimation, Zoom: 1},
				}
				teaser := c.Subtitles[7]
				teaser.Part = TeaserSubtitlePart
				c.Subtitles = append([]Subtitle{teaser}, c.Subtitles...)
			},
		},
		{
			// The example's section stays at w15: a topic title from the end of the hook to w11 is too short.
			name: "a topic title does not fit before the first section",
			cut: func(c *Cut) {
				c.Opening.Hook = &Hook{Lines: []string{}, Until: w7, Animation: NoneHookAnimation, Zoom: 1.3}
				c.Titles = append([]Title{{Text: topicText, Kind: TopicTitleKind, At: w8, Until: w11}}, c.Titles...)
			},
			invalid: "titles[0].until: the topic is shown 1.0 s after the hook",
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

			errs := Validate(cut, transcript)
			if tt.invalid != "" {
				require.Len(t, errs, 1)
				assert.Contains(t, errs[0].Error(), tt.invalid)

				return
			}

			assert.Empty(t, errs)

			length := ReelLength(cut, transcript)
			assert.GreaterOrEqual(t, length, MinReelDuration)
			assert.LessOrEqual(t, length, MaxReelDuration)
		})
	}
}
