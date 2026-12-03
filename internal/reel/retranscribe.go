package reel

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"

	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// Retranscriber transcribes the sound of a rendered round again (reel retranscribe) and compares what is heard with
// the intended text: the words of the parts of timeline.json in the order of the reel, read from transcript.json of
// the source directory (the words of the teaser too).
type Retranscriber struct {
	speech speechTranscriber
	log    *slog.Logger
}

func NewRetranscriber(speech speechTranscriber, log *slog.Logger) *Retranscriber {
	return &Retranscriber{speech: speech, log: log}
}

// RetranscribeResult is what Retranscriber.Retranscribe made.
type RetranscribeResult struct {
	Path         string
	Retranscribe *Retranscribe
}

// Retranscribe transcribes reel.mp4 of the round in dir and writes dir/retranscribe.json. The files are read before
// Whisper is called, so a missing file does not cost a transcription.
func (r *Retranscriber) Retranscribe(ctx context.Context, dir string) (*RetranscribeResult, error) {
	reelPath := filepath.Join(dir, ReelFile)
	if _, err := os.Stat(reelPath); err != nil {
		return nil, fmt.Errorf("failed to find %s in %s: %w: %w", ReelFile, dir, ErrNoRound, err)
	}

	timeline, err := Load[Timeline](filepath.Join(dir, TimelineFile))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoRound, err)
	}

	transcript, err := Load[Transcript](filepath.Join(filepath.Dir(filepath.Clean(dir)), TranscriptFile))
	if err != nil {
		return nil, err
	}

	intended := IntendedTokens(timeline, transcript)

	heardResult, err := r.speech.Transcribe(ctx, transcription.TranscribeData{Path: reelPath, Language: transcript.Language})
	if err != nil {
		return nil, fmt.Errorf("failed to transcribe the reel: %w", err)
	}

	heard := make([]Token, 0, len(heardResult.Words))
	for _, w := range heardResult.Words {
		heard = append(heard, Tokens(w.Word, w.Start)...)
	}

	joints := make([]float64, 0, len(timeline.Joints))
	for _, j := range timeline.Joints {
		joints = append(joints, j.ReelTime)
	}

	out := Compare(intended, heard, joints)

	path := filepath.Join(dir, RetranscribeFile)
	if err := Save(path, out); err != nil {
		return nil, err
	}

	r.log.InfoContext(ctx, "reel: round retranscribed", "dir", dir, "match", out.Match, "diffs", len(out.Diffs))

	return &RetranscribeResult{Path: path, Retranscribe: out}, nil
}

// IntendedTokens are the tokens of the words of the timeline in the order of the reel, the text from the transcript;
// a word missing in the transcript is skipped.
func IntendedTokens(t *Timeline, transcript *Transcript) []Token {
	words := make([]TimelineWord, len(t.Words))
	copy(words, t.Words)
	sort.SliceStable(words, func(i, j int) bool { return words[i].ReelStart < words[j].ReelStart })

	out := make([]Token, 0, len(words))

	for _, w := range words {
		i, ok := transcript.WordIndex(w.ID)
		if !ok {
			continue
		}

		out = append(out, Tokens(transcript.Words[i].Word, w.ReelStart)...)
	}

	return out
}
