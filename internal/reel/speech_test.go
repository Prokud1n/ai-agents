package reel

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/roughcut"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// A clean source as on the first live run (W1.6), synthetic: the room 62 dB under the speech, breaths between the
// phrases over the rough cut's threshold and under the reel's.
const (
	cleanRoom   = -82.0
	cleanVoice  = -20.0
	cleanBreath = -48.0
	sourceSpan  = 6.0
)

// cleanSource is the levels of the source: the room with the spans [start, end, level].
func cleanSource(spans ...[3]float64) *ffmpeg.Levels {
	db := make([]float64, int(math.Round(sourceSpan/ffmpeg.LevelWindow)))

	for i := range db {
		db[i] = cleanRoom
		at := (float64(i) + half) * ffmpeg.LevelWindow

		for _, s := range spans {
			if at >= s[0] && at < s[1] {
				db[i] = s[2]
			}
		}
	}

	return &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: db}
}

// reelOf is the levels of the reel the kept intervals make (the render does not change the gain here).
func reelOf(source *ffmpeg.Levels, keep []roughcut.Interval) *ffmpeg.Levels {
	var db []float64

	for _, iv := range keep {
		from := int(math.Round(iv.Start / source.Window))
		to := min(int(math.Round(iv.End/source.Window)), len(source.DB))
		db = append(db, source.DB[from:to]...)
	}

	return &ffmpeg.Levels{Window: source.Window, DB: db}
}

// TestRenderAndMeasureAgree: reel render cuts by the threshold reel measure checks by. The words of Whisper are
// stretched over the breaths and the room: «день» ends 0.6 s after its sound, «вечер» starts 0.5 s before its sound,
// in a breath; «ночь» holds a pause with a breath inside it. With the reel's threshold no pause and no speech at a
// joint is left; with the rough cut's one the breaths stay in the reel.
func TestRenderAndMeasureAgree(t *testing.T) {
	t.Parallel()

	words := []transcription.Word{
		{Word: "утро", Start: 0.5, End: 0.9}, {Word: "день", Start: 1.0, End: 2.0},
		{Word: "мимо", Start: 2.3, End: 2.7},
		{Word: "вечер", Start: 2.9, End: 3.8}, {Word: "ночь", Start: 3.9, End: 5.2}, {Word: "снова", Start: 5.3, End: 5.7},
	}
	source := cleanSource(
		[3]float64{0.5, 0.9, cleanVoice}, [3]float64{1.0, 1.4, cleanVoice}, [3]float64{1.7, 1.9, cleanBreath},
		[3]float64{2.3, 2.7, cleanVoice},
		[3]float64{3.0, 3.3, cleanBreath}, [3]float64{3.4, 3.8, cleanVoice}, [3]float64{3.9, 4.2, cleanVoice},
		[3]float64{4.5, 4.7, cleanBreath}, [3]float64{4.9, 5.2, cleanVoice}, [3]float64{5.3, 5.7, cleanVoice},
	)
	levels := NewLevels(source)
	require.True(t, levels.Contrast)

	same := &ffmpeg.Loudness{Integrated: -20}
	level, from := SpeechThreshold(levels, same, same, nil)
	require.Equal(t, SourceShiftedThreshold, from)
	assert.InDelta(t, levels.Threshold, level.Threshold, 0.1, "the threshold of levels.json")
	assert.Less(t, cleanBreath, level.Threshold, "a breath is under it")
	assert.Greater(t, cleanBreath, level.Ending, "and over the rough cut's one")

	tests := []struct {
		name    string
		options roughcut.SpeechOptions
		pauses  bool
	}{
		{name: "the reel's threshold: no breaths and pauses left", options: SpeechOptions()},
		{name: "the rough cut's threshold: the breaths stay", pauses: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var keep []roughcut.Interval

			for _, span := range [][2]int{{0, 1}, {3, 5}} {
				keep = append(keep, roughcut.CutSpan(&roughcut.SpanData{
					Words: words, From: span[0], To: span[1], Levels: source, Duration: sourceSpan, FrameRate: testRate,
					MaxPause: PauseLimit, Speech: tt.options,
				})...)
			}

			reel := reelOf(source, keep)
			pauses := FindPauses(reel, level, MinPause, nil)

			if !tt.pauses {
				assert.Empty(t, pauses)

				at := 0.0
				for _, iv := range keep[:len(keep)-1] {
					at += iv.End - iv.Start
					before, after := JointLevels(reel, at, JointReach)
					assert.LessOrEqual(t, max(before, after), level.Threshold, "no speech at the joint at %.2f", at)
				}

				return
			}

			assert.NotEmpty(t, pauses)
		})
	}
}
