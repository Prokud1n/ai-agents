package reel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// The levels of the suspect words of the tests: the room at -70 dB, the speech at -15 dB, a silence of a repeat at
// -65 dB (under the ending level of -48: floor + 40 % of the range).
const (
	suspectRoom    = -70.0
	suspectSpeech  = -15.0
	suspectSilence = -65.0
	suspectLength  = 4.0
)

// suspectWords are the synthetic words of the suspect tests and the sound of each: a repeat merged into one word (two
// bursts 0.12 s apart), a long vowel said without a silence, a short word, a word with a closure of 0.04 s.
var suspectWords = []Word{
	{ID: w0, Word: "да", Start: 0.1, End: 0.9},
	{ID: idW1, Word: "фраза", Start: 1.0, End: 2.0},
	{ID: w2, Word: "три", Start: 2.2, End: 2.6},
	{ID: w3, Word: "отпуск", Start: 2.8, End: 3.4},
}

// suspectLevels is levels.json of the suspect words: the speech over each word but the silences inside them.
func suspectLevels() *Levels {
	db := make([]float64, int(suspectLength/ffmpeg.LevelWindow))
	set := func(from, to, level float64) {
		for i := int(from/ffmpeg.LevelWindow + 0.5); i < int(to/ffmpeg.LevelWindow+0.5); i++ {
			db[i] = level
		}
	}

	set(0, suspectLength, suspectRoom)

	for _, w := range suspectWords {
		set(w.Start+0.05, w.End-0.05, suspectSpeech)
	}

	set(1.40, 1.52, suspectSilence) // the repeat: two bursts of «фраза»
	set(3.08, 3.12, suspectSilence) // the closure of «отпуск»: a dip, not a silence

	return NewLevels(&ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: db})
}

func TestMarkSuspects(t *testing.T) {
	t.Parallel()

	levels := suspectLevels()
	require.True(t, levels.Contrast)

	transcript := &Transcript{Language: langRU, Duration: suspectLength, Words: append([]Word{}, suspectWords...)}
	marked := MarkSuspects(transcript, levels)

	tests := []struct {
		name    string
		index   int
		bursts  int
		suspect bool
	}{
		// 0.8 s for two letters (0.29 s expected): suspect by its length, one burst.
		{name: "a long vowel: by the length, no bursts", index: 0, suspect: true},
		// 1.0 s is twice the 0.5 s of five letters, not longer: suspect by its two bursts only.
		{name: "a repeat merged into one word: two bursts", index: 1, bursts: 2, suspect: true},
		{name: "a short word", index: 2},
		{name: "a closure shorter than SuspectGap is not a silence", index: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := marked.Words[tt.index]
			assert.Equal(t, tt.bursts, got.Bursts)
			assert.Equal(t, tt.suspect, got.Suspect)

			want := suspectWords[tt.index]
			assert.Equal(t, want.ID, got.ID, "the ids stay")
			assert.InDelta(t, want.Start, got.Start, 1e-9)
			assert.InDelta(t, want.End, got.End, 1e-9)
		})
	}

	assert.Equal(t, 2, SuspectCount(marked))
	assert.Equal(t, suspectWords, transcript.Words, "the input is not changed")

	plain := MarkSuspects(transcript, &Levels{Window: ffmpeg.LevelWindow})
	assert.Zero(t, plain.Words[1].Bursts, "no contrast: no bursts")
	assert.True(t, plain.Words[0].Suspect, "the length is counted without the levels")
}

// TestWordBursts: the bursts and the sound of a word (W2.3 review): a run of 1–3 windows of the word before it at its
// edge is not a burst, a word Whisper stretched to 0.8 s over 0.2 s of its sound is not suspect, a repeat with 0.1 s of
// silence in the middle is two bursts.
func TestWordBursts(t *testing.T) {
	t.Parallel()

	db := make([]float64, int(5/ffmpeg.LevelWindow))
	for i := range db {
		db[i] = suspectRoom
	}

	loud := func(from, to float64) {
		for i := int(from/ffmpeg.LevelWindow + 0.5); i < int(to/ffmpeg.LevelWindow+0.5); i++ {
			db[i] = suspectSpeech
		}
	}

	loud(0.97, 1.03) // the tail of the word before: 3 windows inside this one
	loud(1.15, 1.5)
	loud(2.3, 2.5)
	loud(3.05, 3.3)
	loud(3.4, 3.75)

	levels := NewLevels(&ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: db})
	require.True(t, levels.Contrast)

	tests := []struct {
		name    string
		word    Word
		bursts  int
		sound   float64
		suspect bool
	}{
		{name: "an edge run of 3 windows is the word before", word: Word{Word: "мост", Start: 1.0, End: 1.6}, bursts: 1,
			sound: 0.35},
		{name: "0.8 s by Whisper, 0.2 s of sound: not suspect", word: Word{Word: "эх", Start: 2.0, End: 2.8}, bursts: 1,
			sound: 0.2},
		{name: "a repeat with 0.1 s of silence in the middle: two bursts", word: Word{Word: "рывок", Start: 3.0, End: 3.8},
			bursts: 2, sound: 0.7, suspect: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bursts, sound := wordBursts(levels, tt.word.Start, tt.word.End)
			assert.Equal(t, tt.bursts, bursts)
			assert.InDelta(t, tt.sound, sound, 0.011)

			marked := MarkSuspects(&Transcript{Words: []Word{tt.word}}, levels)
			assert.Equal(t, tt.suspect, marked.Words[0].Suspect)
		})
	}
}

func TestExpectedWordDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected float64
	}{
		{name: "four letters: about 0.4 s", input: "семь", expected: 0.43},
		{name: "the punctuation is not counted", input: "да,", expected: 0.29},
		{name: "digits are", input: "10", expected: 0.29},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, ExpectedWordDuration(tt.input), 1e-9)
		})
	}
}

func TestSuspectWordsOfTheReel(t *testing.T) {
	t.Parallel()

	transcript := &Transcript{Language: langRU, Duration: suspectLength, Words: append([]Word{}, suspectWords...)}
	timeline := &Timeline{
		Parts: []TimelinePart{
			{Kind: TeaserPartKind, From: idW1, To: w2, ReelStart: 0, ReelEnd: 1.6},
			{Kind: MainPartKind, From: w0, To: w2, ReelStart: 1.6, ReelEnd: 4.0},
		},
		// «фраза» is in the teaser and in the main part; «три» is not suspect.
		Words: []TimelineWord{
			{ID: w0, ReelStart: 1.7, ReelEnd: 2.5, Part: 1},
			{ID: idW1, ReelStart: 2.6, ReelEnd: 3.6, Part: 1},
			{ID: idW1, ReelStart: 0.1, ReelEnd: 1.1, Part: 0},
			{ID: w2, ReelStart: 1.2, ReelEnd: 1.5, Part: 0},
		},
	}

	got := SuspectWords(timeline, transcript, suspectLevels())

	assert.Equal(t, []MeasureSuspectWord{
		{ID: idW1, ReelStart: 0.1, ReelEnd: 1.1, Bursts: 2, Duration: 1},
		{ID: w0, ReelStart: 1.7, ReelEnd: 2.5, Duration: 0.8},
		{ID: idW1, ReelStart: 2.6, ReelEnd: 3.6, Bursts: 2, Duration: 1},
	}, got)
	assert.InDelta(t, 1.6, TeaserDuration(timeline), 1e-9)

	assert.Empty(t, SuspectWords(timeline, nil, nil), "no transcript: none")
	assert.NotNil(t, SuspectWords(timeline, nil, nil), "[] in measure.json")
	assert.Zero(t, TeaserDuration(&Timeline{Parts: []TimelinePart{{Kind: MainPartKind, ReelEnd: 3}}}), "no teaser")
}

// TestPrepareMarksSuspects: reel transcribe of a prepared source directory with a transcript.json of before W2.3 marks
// its suspect words (no probe, no Whisper; the ids stay), and with nothing more to mark it fails as before.
func TestPrepareMarksSuspects(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	old := &Transcript{Language: langRU, Duration: suspectLength, Words: append([]Word{}, suspectWords...)}
	require.NoError(t, Save(filepath.Join(dir, TranscriptFile), old))
	require.NoError(t, Save(filepath.Join(dir, LevelsFile), suspectLevels()))
	require.NoError(t, Save(filepath.Join(dir, SourceFile), &Source{}))

	speech := &countingSpeech{}
	preparer := NewPreparer(speech, failingMedia{}, discardLog())

	result, err := preparer.Prepare(t.Context(), &PrepareData{Source: testSource, Dir: dir})
	require.NoError(t, err)
	assert.True(t, result.Marked)
	assert.True(t, result.Reused)
	assert.Equal(t, 2, result.Suspects)
	assert.Zero(t, speech.calls)

	transcript, err := Load[Transcript](filepath.Join(dir, TranscriptFile))
	require.NoError(t, err)
	require.Len(t, transcript.Words, len(suspectWords))
	assert.Equal(t, 2, transcript.Words[1].Bursts)
	assert.True(t, transcript.Words[1].Suspect)

	for i, w := range transcript.Words {
		assert.Equal(t, suspectWords[i].ID, w.ID, "the ids stay")
	}

	_, err = preparer.Prepare(t.Context(), &PrepareData{Source: testSource, Dir: dir})
	require.ErrorIs(t, err, ErrTranscriptExists, "nothing more to mark")
}
