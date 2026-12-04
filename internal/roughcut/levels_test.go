package roughcut

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

const (
	testFloor  = -60.0
	testSpeech = -20.0
	testBreath = -50.0 // a breath: above the floor, under the threshold of speech (-44)
	testFPS    = 30.0
)

// soundOf is the level of a sound of the given length (10 ms windows): the floor with the spans at their levels.
func soundOf(duration float64, spans ...[3]float64) *ffmpeg.Levels {
	n := int(math.Round(duration / ffmpeg.LevelWindow))
	db := make([]float64, n)

	for i := range db {
		db[i] = testFloor
		t := (float64(i) + 0.5) * ffmpeg.LevelWindow

		for _, s := range spans {
			if t >= s[0] && t < s[1] {
				db[i] = s[2]
			}
		}
	}

	return &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: db}
}

func TestNewSpeechLevels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     *ffmpeg.Levels
		threshold float64
		none      bool
	}{
		{name: "no levels", input: nil, none: true},
		{name: "a constant tone tells nothing", input: soundOf(5, [3]float64{0, 5, testSpeech}), none: true},
		{
			name:  "speech over the floor: 40 % of the way up",
			input: soundOf(10, [3]float64{1, 4, testSpeech}, [3]float64{5, 8, testSpeech}), threshold: -44,
		},
		{
			name:  "a low contrast: at least 10 dB above the floor",
			input: soundOf(10, [3]float64{1, 4, -42}, [3]float64{5, 8, -42}), threshold: -50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := newSpeechLevels(tt.input)
			if tt.none {
				assert.Nil(t, got)

				return
			}

			require.NotNil(t, got)
			assert.InDelta(t, tt.threshold, got.threshold, 1e-9)
		})
	}
}

func TestSpeechEdges(t *testing.T) {
	t.Parallel()

	// A word whose sound runs 0.15 s past Whisper's end (an eaten ending) with the closure of a stop in it, and the next
	// one whose sound starts 0.1 s before Whisper's start.
	levels := newSpeechLevels(soundOf(4,
		[3]float64{0.5, 1.2, testSpeech}, [3]float64{1.28, 1.35, testSpeech}, [3]float64{2.4, 3, testSpeech}))
	require.NotNil(t, levels)

	tests := []struct {
		name     string
		got      float64
		expected float64
	}{
		{name: "the ending heard after Whisper's end, over the closure of the stop", got: levels.heardEdge(1.2, 1.2, 1.5, forward, maxQuietEnding), expected: 1.35},
		{name: "not past the limit", got: levels.heardEdge(1.2, 1.2, 1.3, forward, maxQuietEnding), expected: 1.3},
		{name: "a late start found earlier", got: levels.speechStart(2.5, 2.5, 2.2), expected: 2.4},
		{name: "silence: Whisper's edge stays", got: levels.speechStart(3.5, 3.5, 3.2), expected: 3.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, tt.got, 1e-9)
		})
	}
}

func TestCutGridPause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input *ffmpeg.Levels
		cut   bool
		end   float64
		next  float64
	}{
		{
			// The pause heard is 1.0–2.4: the tail of the first phrase ends at the latest of the equally quiet frames
			// 0.06–0.10 s after its sound, the next starts so that a breath of 0.15 s (± half a frame) is left.
			name:  "a long pause becomes a breath",
			input: soundOf(4, [3]float64{0.2, 1.0, testSpeech}, [3]float64{2.4, 3, testSpeech}),
			cut:   true, end: 33.0 / testFPS, next: 70.0 / testFPS,
		},
		{
			// A breath before the next phrase is not speech: it is cut with the pause.
			name: "the breath in the pause is cut",
			input: soundOf(4, [3]float64{0.2, 1.0, testSpeech}, [3]float64{2.0, 2.3, testBreath},
				[3]float64{2.4, 3, testSpeech}),
			cut: true, end: 33.0 / testFPS, next: 70.0 / testFPS,
		},
		{
			// Whisper says 1.0–1.5, but the word goes on to 1.3: the silence heard (0.2 s) is short, nothing is cut.
			name:  "a pause shorter than heard stays",
			input: soundOf(4, [3]float64{0.2, 1.3, testSpeech}, [3]float64{1.5, 3, testSpeech}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			grid := &cutGrid{levels: newSpeechLevels(tt.input), fps: testFPS}
			require.NotNil(t, grid.levels)

			prevEnd, nextStart := 1.0, 2.5
			if !tt.cut {
				nextStart = 1.5
			}

			end, next, ok := grid.pause(word("раз", 0.2, prevEnd), word("два", nextStart, 3), 0.3)
			require.Equal(t, tt.cut, ok)

			if !tt.cut {
				return
			}

			assert.InDelta(t, tt.end, end, 1e-6)
			assert.InDelta(t, tt.next, next, 1e-6)
			assert.InDelta(t, breathPause, (end-1.0)+(2.4-next), 0.5/testFPS+1e-6, "a breath of silence is left")
			assert.GreaterOrEqual(t, end-1.0, tailMin-1e-6, "the tail of the phrase")
			assert.GreaterOrEqual(t, 2.4-next, leadMin-1e-6, "the lead of the next one")
		})
	}
}

// TestCutGridPauseStretchedWords: Whisper's edges lie in the silence (a late end, an early start, both edges meeting
// in the middle of a real pause): the pause is measured from the sound inside the words and still becomes a breath.
func TestCutGridPauseStretchedWords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		input      *ffmpeg.Levels
		prev, next transcription.Word
		heardEnd   float64
		heardStart float64
	}{
		{
			name:  "the end late by 0.35 s",
			input: soundOf(4, [3]float64{0.2, 1.0, testSpeech}, [3]float64{2.4, 3, testSpeech}),
			prev:  word("раз", 0.2, 1.35), next: word("два", 2.4, 3), heardEnd: 1.0, heardStart: 2.4,
		},
		{
			name:  "the start early by 0.3 s",
			input: soundOf(4, [3]float64{0.2, 1.0, testSpeech}, [3]float64{2.4, 3, testSpeech}),
			prev:  word("раз", 0.2, 1.0), next: word("два", 2.1, 3), heardEnd: 1.0, heardStart: 2.4,
		},
		{
			// A short word (its sound 0.3 s) stretched by 0.35 s: its middle is in the silence.
			name:  "a short word late by 0.35 s",
			input: soundOf(4, [3]float64{0.8, 1.1, testSpeech}, [3]float64{2.4, 3, testSpeech}),
			prev:  word("раз", 0.8, 1.45), next: word("два", 2.4, 3), heardEnd: 1.1, heardStart: 2.4,
		},
		{
			// The sound 0.8–1.1 and from 1.9, Whisper says 0.8–1.5 | 1.5–2.2: the pause is not seen by the margins at all.
			name:  "the edges meet in the middle of a pause of 0.8 s",
			input: soundOf(4, [3]float64{0.8, 1.1, testSpeech}, [3]float64{1.9, 3, testSpeech}),
			prev:  word("раз", 0.8, 1.5), next: word("два", 1.5, 2.2), heardEnd: 1.1, heardStart: 1.9,
		},
		{
			// A short word (0.3 s of sound) late by 0.35 s, the next one early by 0.4 s: they almost meet.
			name:  "a short word stretched, the edges meet inside a pause of 0.8 s",
			input: soundOf(4, [3]float64{1.0, 1.3, testSpeech}, [3]float64{2.1, 3, testSpeech}),
			prev:  word("раз", 1.0, 1.65), next: word("два", 1.7, 2.6), heardEnd: 1.3, heardStart: 2.1,
		},
		{
			// Whisper puts no pause between the words at all, the sound has 0.8 s of silence.
			name:  "the edges meet inside a pause of 0.8 s",
			input: soundOf(4, [3]float64{0.2, 1.0, testSpeech}, [3]float64{1.8, 3, testSpeech}),
			prev:  word("раз", 0.2, 1.4), next: word("два", 1.4, 3), heardEnd: 1.0, heardStart: 1.8,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			grid := &cutGrid{levels: newSpeechLevels(tt.input), fps: testFPS}
			require.NotNil(t, grid.levels)

			end, next, ok := grid.pause(tt.prev, tt.next, 0.3)
			require.True(t, ok, "the pause is cut")

			assert.InDelta(t, breathPause, (end-tt.heardEnd)+(tt.heardStart-next), 0.5/testFPS+1e-6,
				"a breath of silence is left")
			assert.GreaterOrEqual(t, end-tt.heardEnd, tailMin-1e-6, "the tail of the phrase")
			assert.GreaterOrEqual(t, tt.heardStart-next, leadMin-1e-6, "the lead of the next one")
			assert.Greater(t, end, (tt.prev.Start+tt.prev.End)/2, "the word keeps its middle")
			assert.Less(t, next, (tt.next.Start+tt.next.End)/2, "the next word keeps its middle")
		})
	}
}

// TestQuietEndingKept: a fricative ending (-48 dBFS: under the threshold of speech, -44, well over the floor, -60)
// that Whisper ends with is not silence: the edge is not moved inside the word, the ending keeps its tail.
func TestQuietEndingKept(t *testing.T) {
	t.Parallel()

	const fricative = -48.0

	levels := soundOf(4, [3]float64{0.2, 0.9, testSpeech}, [3]float64{0.9, 1.0, fricative},
		[3]float64{2.4, 3, testSpeech})
	grid := &cutGrid{levels: newSpeechLevels(levels), fps: testFPS}
	require.NotNil(t, grid.levels)
	require.Less(t, fricative, grid.levels.threshold, "the ending is under the threshold of speech")

	assert.InDelta(t, 1.0, grid.levels.heardEdge(1.0, innerEnd(word("раз", 0.2, 1.0)), 1.3, forward, maxQuietEnding), 1e-9,
		"the end stays at the end of the ending")

	end, _, ok := grid.pause(word("раз", 0.2, 1.0), word("два", 2.4, 3), 0.3)
	require.True(t, ok)
	assert.GreaterOrEqual(t, end, 1.0+tailMin-1e-6, "the ending and its tail are kept")
}

// TestCutGridAroundBreath: the quietest frame before the next word is right at it (a breath before it is louder), so
// the silence left around the removed word would be short: the next word starts earlier, not before the removed one.
func TestCutGridAroundBreath(t *testing.T) {
	t.Parallel()

	levels := soundOf(4, [3]float64{0.2, 1.0, testSpeech}, [3]float64{1.12, 1.38, testSpeech},
		[3]float64{1.38, 1.455, testBreath}, [3]float64{1.51, 2, testSpeech})
	grid := &cutGrid{levels: newSpeechLevels(levels), fps: testFPS}
	require.NotNil(t, grid.levels)
	require.InDelta(t, 44.0/testFPS, grid.quietest(1.4, 1.47, false), 1e-6, "the quietest frame, 0.043 s before the word")

	settings := testSettings()
	settings.PadBefore, settings.PadAfter = defaultPadBefore, defaultPadAfter

	end, next := grid.around(word("раз", 0.2, 1.0), word("два", 1.51, 2), 1.12, 1.38, settings)

	assert.InDelta(t, 33.0/testFPS, end, 1e-6, "the tail: the latest quiet frame 0.06–0.10 s after the sound")
	assert.InDelta(t, 43.0/testFPS, next, 1e-6, "one frame earlier than the quietest, into the breath")
	assert.GreaterOrEqual(t, next, 1.38, "never into the removed word")
	assert.GreaterOrEqual(t, (end-1.0)+(1.51-next), breathPause-1e-6, "at least a breath of silence")
}

// TestPauseKeepsQuietEndings (T3.26): at a pause a quiet fricative of 0.2 s (-48 dBFS, under the threshold of speech)
// and the closure of a stop (0.08 s of silence) with its quiet burst (0.04 s) stay with their tail.
func TestPauseKeepsQuietEndings(t *testing.T) {
	t.Parallel()

	const quiet = -48.0

	tests := []struct {
		name     string
		spans    [][3]float64
		soundEnd float64
	}{
		{
			name:     "a fricative of 0.2 s",
			spans:    [][3]float64{{0.2, 1.0, testSpeech}, {1.0, 1.2, quiet}},
			soundEnd: 1.2,
		},
		{
			name:     "a closure and a quiet burst",
			spans:    [][3]float64{{0.2, 1.0, testSpeech}, {1.08, 1.12, quiet}},
			soundEnd: 1.12,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			spans := append([][3]float64{{2.4, 3, testSpeech}}, tt.spans...)
			grid := &cutGrid{levels: newSpeechLevels(soundOf(4, spans...)), fps: testFPS}
			require.NotNil(t, grid.levels)
			require.Less(t, quiet, grid.levels.threshold, "the ending is under the threshold of speech")

			end, _, ok := grid.pause(word("раз", 0.2, tt.soundEnd), word("два", 2.4, 3), 0.3)
			require.True(t, ok)
			assert.GreaterOrEqual(t, end, tt.soundEnd-1e-6, "the quiet ending is kept")
		})
	}
}

// TestCutGridAroundQuietWord (T3.26): the word before a cut is said quietly all through (under the threshold of
// speech), the next one is stretched far into the silence, so the second pass of around looks for the edges down to
// minWordSound: the quiet word is not cut off.
func TestCutGridAroundQuietWord(t *testing.T) {
	t.Parallel()

	const quiet = -48.0

	levels := soundOf(4, [3]float64{0.5, 0.9, quiet}, [3]float64{1.5, 1.8, testSpeech}, [3]float64{2.7, 3.2, testSpeech})
	grid := &cutGrid{levels: newSpeechLevels(levels), fps: testFPS}
	require.NotNil(t, grid.levels)
	require.Less(t, quiet, grid.levels.threshold, "the word is under the threshold of speech")

	settings := testSettings()
	settings.MaxPause, settings.PadBefore, settings.PadAfter = 0.3, defaultPadBefore, defaultPadAfter

	end, next := grid.around(word("да", 0.5, 0.9), word("два", 1.85, 3.2), 1.5, 1.8, settings)

	assert.GreaterOrEqual(t, end, 0.9+tailMin-1e-6, "the quiet word and its tail are kept")
	assert.LessOrEqual(t, (end-0.9)+(2.7-next), settings.MaxPause+1e-6, "no long pause at the joint")
}

// TestTailKeepsTheDecay: a phrase that dies away into digital silence (a quiet room, a gate on the phone) keeps its
// decay: the threshold is measured from the silence, so the fading sound is still speech, and the tail is cut after it.
func TestTailKeepsTheDecay(t *testing.T) {
	t.Parallel()

	const (
		decayFrom = 1.0
		decayTo   = 1.2
		digital   = -120.0
	)

	levels := soundOf(4, [3]float64{0.2, decayFrom, testSpeech}, [3]float64{2.4, 3, testSpeech})
	for i := range levels.DB {
		mid := (float64(i) + 0.5) * levels.Window

		switch {
		case mid >= decayFrom && mid < decayTo:
			levels.DB[i] = testSpeech + (digital-testSpeech)*(mid-decayFrom)/(decayTo-decayFrom)
		case levels.DB[i] == testFloor:
			levels.DB[i] = digital
		}
	}

	grid := &cutGrid{levels: newSpeechLevels(levels), fps: testFPS}
	require.NotNil(t, grid.levels)

	// Whisper ends the word before its sound does.
	end, _, ok := grid.pause(word("раз", 0.2, 0.95), word("два", 2.5, 3), 0.3)
	require.True(t, ok)

	audible := decayFrom + (decayTo-decayFrom)*(grid.levels.threshold-testSpeech)/(digital-testSpeech)
	assert.GreaterOrEqual(t, end, audible+tailMin-1e-6, "the decay down to the threshold (%.1f dB) is kept, with a tail",
		grid.levels.threshold)
}

// TestRoomNoiseOverDigitalSilence: a quarter of the sound is digital silence (a gate), the pauses between the
// phrases have the noise of the room (-65 dBFS): the floor is the room noise, not the silence, so the pause is cut.
func TestRoomNoiseOverDigitalSilence(t *testing.T) {
	t.Parallel()

	const (
		digital = -120.0
		room    = -65.0
	)

	levels := soundOf(10, [3]float64{0, 1, digital}, [3]float64{1, 4, testSpeech}, [3]float64{4, 5, room},
		[3]float64{5, 8, testSpeech}, [3]float64{8, 8.5, room}, [3]float64{8.5, 10, digital})

	floor, _, ok := levelStats(levels)
	require.True(t, ok)
	assert.InDelta(t, room, floor, 1e-9, "the floor is the room noise")

	grid := &cutGrid{levels: newSpeechLevels(levels), fps: testFPS}
	require.NotNil(t, grid.levels)
	assert.InDelta(t, -47.0, grid.levels.threshold, 1e-9, "40 percent of the way from the room noise to the speech")

	end, next, ok := grid.pause(word("раз", 1, 4), word("два", 5, 8), 0.3)
	require.True(t, ok, "the pause with the room noise is cut")
	assert.InDelta(t, breathPause, (end-4)+(5-next), 0.5/testFPS+1e-6, "a breath is left")
}

func TestLevelStatsDigitalSilence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    *ffmpeg.Levels
		expected float64
	}{
		{
			name:     "no digital silence: the 10th percentile",
			input:    soundOf(10, [3]float64{1, 4, testSpeech}, [3]float64{5, 8, testSpeech}),
			expected: testFloor,
		},
		{
			// The audible windows are the speech only: their floor is not the noise, the floor is held at -90.
			name:     "all the pauses are digital silence",
			input:    soundOf(10, [3]float64{0, 10, -120}, [3]float64{1, 4, testSpeech}, [3]float64{5, 8, -30}),
			expected: digitalFloor,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			floor, _, ok := levelStats(tt.input)
			require.True(t, ok)
			assert.InDelta(t, tt.expected, floor, 1e-9)
		})
	}
}
