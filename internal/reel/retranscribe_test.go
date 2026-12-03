package reel

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// heardSpeech hears the given words in the reel and remembers what it was asked.
type heardSpeech struct {
	words []transcription.Word
	data  transcription.TranscribeData
	calls int
}

func (h *heardSpeech) Transcribe(_ context.Context, data transcription.TranscribeData) (*transcription.Result, error) {
	h.calls++
	h.data = data

	return &transcription.Result{Language: data.Language, Words: h.words}, nil
}

func TestRetranscribe(t *testing.T) {
	t.Parallel()

	round := writeRound(t, false)
	speech := &heardSpeech{words: []transcription.Word{
		{Word: "Утро,", Start: 0.2, End: 0.8},
		{Word: "зарядка.", Start: 0.9, End: 1.5},
		{Word: "Ну", Start: 1.8, End: 1.9},
		{Word: "растяжка!", Start: 2.9, End: 3.6},
	}}

	result, err := NewRetranscriber(speech, discardLog()).Retranscribe(t.Context(), round)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(round, ReelFile), speech.data.Path)
	assert.Equal(t, langRU, speech.data.Language, "the language of the source")

	r := result.Retranscribe
	assert.Equal(t, "утро зарядка планка растяжка", r.Intended)
	assert.Equal(t, "утро зарядка ну растяжка", r.Heard)
	assert.InDelta(t, 0.75, r.Match, 1e-9)
	assert.Equal(t, []RetranscribeDiff{
		{ReelTime: 2.2, NearJoint: new(1.85), Intended: wordThree, Heard: wordWell, Kind: ChangedDiffKind},
	}, r.Diffs)

	saved, err := Load[Retranscribe](result.Path)
	require.NoError(t, err)
	assert.Equal(t, r, saved)
}

func TestRetranscribeNeedsARound(t *testing.T) {
	t.Parallel()

	speech := &heardSpeech{}

	_, err := NewRetranscriber(speech, discardLog()).Retranscribe(t.Context(), t.TempDir())

	require.ErrorIs(t, err, ErrNoRound)
	assert.Zero(t, speech.calls, "Whisper is not paid for a missing round")
}

func TestIntendedTokens(t *testing.T) {
	t.Parallel()

	transcript := &Transcript{Words: []Word{
		{ID: w0, Word: "Ещё"}, {ID: idW1, Word: "кто-то"}, {ID: w2, Word: "пришёл."},
	}}
	tl := &Timeline{Words: []TimelineWord{
		{ID: w2, ReelStart: 0.5}, // the teaser repeats a word of the main part
		{ID: w0, ReelStart: 2},
		{ID: idW1, ReelStart: 2.5},
		{ID: w9, ReelStart: 2.8}, // not in the transcript
		{ID: w2, ReelStart: 3},
	}}

	assert.Equal(t, []Token{
		{Text: "пришел", Time: 0.5}, {Text: "еще", Time: 2}, {Text: "кто", Time: 2.5}, {Text: "то", Time: 2.5},
		{Text: "пришел", Time: 3},
	}, IntendedTokens(tl, transcript))
}
