package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

const (
	quiet  = -70.0
	speech = -20.0
	thr    = -40.0
)

// levelRuns builds 10 ms levels: the runs alternate quiet and speech, starting with quiet, each the given number of
// windows.
func levelRuns(runs ...int) *ffmpeg.Levels {
	var db []float64

	level := quiet
	for _, n := range runs {
		for range n {
			db = append(db, level)
		}

		if level == quiet {
			level = speech
		} else {
			level = quiet
		}
	}

	return &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: db}
}

func TestFindPauses(t *testing.T) {
	t.Parallel()

	// words of speech for the burst cases: 0.1–0.6 s and 1.4–1.9 s
	words := []TimelineWord{{ID: w0, ReelStart: 0.1, ReelEnd: 0.6}, {ID: idW1, ReelStart: 1.4, ReelEnd: 1.9}}

	tests := []struct {
		name     string
		input    *ffmpeg.Levels
		words    []TimelineWord
		expected []MeasurePause
	}{
		{name: "no levels", expected: []MeasurePause{}},
		{
			name: "a breath between the words does not break a pause", input: levelRuns(10, 50, 30, 20, 30, 50), words: words,
			expected: []MeasurePause{{ReelStart: 0.6, ReelEnd: 1.4, Length: 0.8}},
		},
		{
			name: "without the words the breath is speech", input: levelRuns(10, 50, 30, 20, 30, 50),
			expected: []MeasurePause{{ReelStart: 0.6, ReelEnd: 0.9, Length: 0.3}, {ReelStart: 1.1, ReelEnd: 1.4, Length: 0.3}},
		},
		{
			name: "a burst within the margin of a word is speech", input: levelRuns(10, 50, 30, 20, 30, 50),
			words:    append([]TimelineWord{{ID: w2, ReelStart: 1.12, ReelEnd: 1.3}}, words...),
			expected: []MeasurePause{{ReelStart: 0.6, ReelEnd: 0.9, Length: 0.3}, {ReelStart: 1.1, ReelEnd: 1.4, Length: 0.3}},
		},
		{name: "silence at the edges is not a pause", input: levelRuns(50, 100, 80), expected: []MeasurePause{}},
		{name: "a short gap is not a pause", input: levelRuns(10, 50, 20, 50), expected: []MeasurePause{}},
		{
			name: "a long gap is", input: levelRuns(10, 50, 40, 50, 10),
			expected: []MeasurePause{{ReelStart: 0.6, ReelEnd: 1.0, Length: 0.4}},
		},
		{
			name: "a click does not break a pause", input: levelRuns(10, 50, 20, 2, 20, 50),
			expected: []MeasurePause{{ReelStart: 0.6, ReelEnd: 1.02, Length: 0.42}},
		},
		{
			name: "two pauses", input: levelRuns(0, 30, 30, 30, 70, 30),
			expected: []MeasurePause{{ReelStart: 0.3, ReelEnd: 0.6, Length: 0.3}, {ReelStart: 0.9, ReelEnd: 1.6, Length: 0.7}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, FindPauses(tt.input, SpeechLevel{Threshold: thr, Ending: thr}, MinPause, tt.words))
		})
	}
}

func TestJointLevels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		input          *ffmpeg.Levels
		at             float64
		expectedBefore float64
		expectedAfter  float64
	}{
		{name: "in a silence", input: levelRuns(100, 50), at: 0.5, expectedBefore: quiet, expectedAfter: quiet},
		{name: "speech right after", input: levelRuns(50, 50), at: 0.48, expectedBefore: quiet, expectedAfter: speech},
		{name: "speech right before", input: levelRuns(0, 50, 50), at: 0.52, expectedBefore: speech, expectedAfter: quiet},
		{name: "speech beyond the reach", input: levelRuns(50, 50), at: 0.46, expectedBefore: quiet, expectedAfter: quiet},
		{name: "the voice 40 ms after the joint", input: levelRuns(54, 50), at: 0.5, expectedBefore: quiet, expectedAfter: quiet},
		{name: "the voice 20 ms after the joint", input: levelRuns(52, 50), at: 0.5, expectedBefore: quiet, expectedAfter: speech},
		{name: "past the end", input: levelRuns(10), at: 0.5, expectedBefore: silentLevel, expectedAfter: silentLevel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before, after := JointLevels(tt.input, tt.at, JointReach)

			assert.InDelta(t, tt.expectedBefore, before, 1e-9)
			assert.InDelta(t, tt.expectedAfter, after, 1e-9)
		})
	}
}

func TestSoundOnset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     *ffmpeg.Levels
		at        float64
		notBefore float64
		expected  float64
		found     bool
	}{
		{name: "the sound starts later than Whisper says", input: levelRuns(112, 50), at: 1.0, expected: 1.12, found: true},
		{name: "the sound starts earlier", input: levelRuns(90, 50), at: 1.0, expected: 0.9, found: true},
		{name: "no sound within the reach", input: levelRuns(140, 50), at: 1.0},
		{name: "speech goes on from the word before", input: levelRuns(10, 200), at: 1.0, notBefore: 0.9},
		{name: "speech from the start of the reel", input: levelRuns(0, 200), at: 0.1, expected: 0, found: true},
		{name: "no levels", at: 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := SoundOnset(tt.input, SpeechLevel{Threshold: thr, Ending: thr}, tt.at, tt.notBefore, OnsetReach)

			assert.Equal(t, tt.found, ok)
			assert.InDelta(t, tt.expected, got, 1e-9)
		})
	}
}

// TestSoundOnsetQuietStart: the quiet start of the sound (under the threshold, over the ending level) is the onset of
// the word, as reel render counts it; at most roughcut.MaxQuietEnding of it.
func TestSoundOnsetQuietStart(t *testing.T) {
	t.Parallel()

	const (
		ending = -50.0
		quietS = -45.0 // a fricative before the vowel
	)

	tests := []struct {
		name     string
		quiet    int // windows of the quiet start before the speech at 1.0 s
		expected float64
	}{
		{name: "none: at the speech", expected: 1.0},
		{name: "a quiet start of 0.05 s", quiet: 5, expected: 0.95},
		{name: "at most 0.15 s of it", quiet: 25, expected: 0.85},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := levelRuns(100, 50)
			for i := 100 - tt.quiet; i < 100; i++ {
				l.DB[i] = quietS
			}

			got, ok := SoundOnset(l, SpeechLevel{Threshold: thr, Ending: ending}, 1.05, 0, OnsetReach)

			assert.True(t, ok)
			assert.InDelta(t, tt.expected, got, 1e-9)
		})
	}
}

func TestFindPausesWithoutEndings(t *testing.T) {
	t.Parallel()

	const (
		ending    = -50.0 // the rough cut's threshold
		fricative = -45.0 // under thr, over ending
	)

	// speech 0–0.5 s, a quiet ending of n windows, silence to 0.5 s + quiet windows, speech of 0.3 s
	withEnding := func(quiet, n int) *ffmpeg.Levels {
		l := levelRuns(0, 50, quiet, 30)
		for i := 50; i < 50+n; i++ {
			l.DB[i] = fricative
		}

		return l
	}

	closureEnding := func() *ffmpeg.Levels {
		l := levelRuns(0, 50, 70, 30)
		for i := 54; i < 74; i++ {
			l.DB[i] = fricative
		}

		return l
	}

	tests := []struct {
		name     string
		input    *ffmpeg.Levels
		expected []MeasurePause
	}{
		{
			name: "the ending of the speech is not in the pause", input: withEnding(70, 10),
			expected: []MeasurePause{{ReelStart: 0.6, ReelEnd: 1.2, Length: 0.6}},
		},
		{
			name: "at most roughcut.MaxQuietEnding of it", input: withEnding(70, 30),
			expected: []MeasurePause{{ReelStart: 0.65, ReelEnd: 1.2, Length: 0.55}},
		},
		{
			name: "a short silence after the ending is not a pause", input: withEnding(35, 20),
			expected: []MeasurePause{},
		},
		{
			// W2.2: 40 ms of a closure, then the fricative for 200 ms — held as the ending (roughcut.JointEnding).
			name: "the ending after a closure is not in the pause", input: closureEnding(),
			expected: []MeasurePause{{ReelStart: 0.74, ReelEnd: 1.2, Length: 0.46}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := FindPauses(tt.input, SpeechLevel{Threshold: thr, Ending: ending}, MinPause, nil)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestSpeechThreshold(t *testing.T) {
	t.Parallel()

	// The floor 60 dB under the loud speech: the rough cut's threshold -44, the reel's 21 dB under the speech.
	sourceLevels := &Levels{Floor: -60, Loud: -20, Threshold: -44, Contrast: true}
	sourceLoudness := &ffmpeg.Loudness{Integrated: -24}
	reelLoudness := &ffmpeg.Loudness{Integrated: -15}

	tests := []struct {
		name           string
		levels         *Levels
		sourceLoudness *ffmpeg.Loudness
		reel           *ffmpeg.Levels
		expected       SpeechLevel
		expectedSource ThresholdSource
	}{
		{
			name: "the source threshold of reel render moved by the gain", levels: sourceLevels,
			sourceLoudness: sourceLoudness, expected: SpeechLevel{Threshold: -32, Ending: -35},
			expectedSource: SourceShiftedThreshold,
		},
		{
			name: "no source loudness: counted on the reel", levels: sourceLevels, reel: levelRuns(100, 100),
			expected: SpeechLevel{Threshold: -41, Ending: -50}, expectedSource: ReelThreshold,
		},
		{
			name: "the source has no contrast", levels: &Levels{}, sourceLoudness: sourceLoudness, reel: levelRuns(100, 100),
			expected: SpeechLevel{Threshold: -41, Ending: -50}, expectedSource: ReelThreshold,
		},
		{name: "nothing to count on", expectedSource: NoThreshold},
		{
			name: "the reel has no contrast", reel: &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: []float64{-30, -31, -30}},
			expectedSource: NoThreshold,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, source := SpeechThreshold(tt.levels, tt.sourceLoudness, reelLoudness, tt.reel)

			assert.Equal(t, tt.expectedSource, source)
			assert.InDelta(t, tt.expected.Threshold, got.Threshold, 1e-9)
			assert.InDelta(t, tt.expected.Ending, got.Ending, 1e-9)
		})
	}
}
