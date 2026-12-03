package reel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// lumaMoments are the shares of the source the luma of source.json is measured at.
var lumaMoments = []float64{0.1, 0.3, 0.5, 0.7, 0.9}

// noZoom: the luma of the whole frame.
const noZoom = 1.0

var (
	// ErrEmptyArgument: a required argument of Prepare is empty.
	ErrEmptyArgument = errors.New("empty argument")
	// ErrTranscriptExists: the source directory has a transcript already; Force replaces it (new ids).
	ErrTranscriptExists = errors.New("transcript.json exists already: its word ids are used by the cuts, -force to replace it")
)

type speechTranscriber interface {
	Transcribe(ctx context.Context, data transcription.TranscribeData) (*transcription.Result, error)
}

type mediaAnalyzer interface {
	Probe(ctx context.Context, path string) (ffmpeg.MediaInfo, error)
	AudioLevels(ctx context.Context, src string) (*ffmpeg.Levels, error)
	MeanLuma(ctx context.Context, path string, moments []float64, toneMap bool, zoom float64) (ffmpeg.Luma, error)
}

// Preparer makes the files of the source directory (reel transcribe): transcript.json (Whisper with the loudness of
// the source), levels.json (the level of the sound and the threshold of speech) and source.json (ffprobe and luma).
type Preparer struct {
	speech speechTranscriber
	media  mediaAnalyzer
	log    *slog.Logger
}

func NewPreparer(speech speechTranscriber, media mediaAnalyzer, log *slog.Logger) *Preparer {
	return &Preparer{speech: speech, media: media, log: log}
}

// Prepare transcribes and measures the source into data.Dir (created if missing). An existing transcript.json is kept
// (ErrTranscriptExists) unless data.Force: the ids of its words are what the cuts of all the rounds refer to. The cheap
// steps that can fail on a bad file go before Whisper, and transcript.json is saved right after it, so a later failure
// does not lose a paid transcription.
func (p *Preparer) Prepare(ctx context.Context, data *PrepareData) (*PrepareResult, error) {
	if data.Source == "" || data.Dir == "" {
		return nil, fmt.Errorf("failed to prepare the source: %w", ErrEmptyArgument)
	}

	files := []string{
		filepath.Join(data.Dir, TranscriptFile), filepath.Join(data.Dir, LevelsFile), filepath.Join(data.Dir, SourceFile),
	}

	if err := checkNoTranscript(files[0], data.Force); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(data.Dir, DirMode); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", data.Dir, err)
	}

	info, err := p.media.Probe(ctx, data.Source)
	if err != nil {
		return nil, fmt.Errorf("failed to probe the source: %w", err)
	}

	measured, err := p.media.AudioLevels(ctx, data.Source)
	if err != nil {
		return nil, fmt.Errorf("failed to measure the sound levels: %w", err)
	}

	result, err := p.speech.Transcribe(ctx, transcription.TranscribeData{Path: data.Source, Language: data.Language})
	if err != nil {
		return nil, fmt.Errorf("failed to transcribe the source: %w", err)
	}

	transcript := NewTranscript(result)
	if err := Save(files[0], transcript); err != nil {
		return nil, err
	}

	levels := NewLevels(measured)
	if err := Save(files[1], levels); err != nil {
		return nil, err
	}

	if err := Save(files[2], NewSource(&info, p.luma(ctx, data.Source, &info))); err != nil {
		return nil, err
	}

	out := &PrepareResult{Words: len(transcript.Words), Duration: transcript.Duration, Contrast: levels.Contrast, Files: files}

	p.log.InfoContext(ctx, "reel: source prepared", "words", out.Words, "duration", out.Duration,
		"contrast", out.Contrast, "dir", data.Dir)

	return out, nil
}

// checkNoTranscript fails with ErrTranscriptExists when path exists and force is not set.
func checkNoTranscript(path string, force bool) error {
	if force {
		return nil
	}

	_, err := os.Stat(path)

	switch {
	case err == nil:
		return fmt.Errorf("failed to prepare the source: %s: %w", path, ErrTranscriptExists)
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("failed to check %s: %w", path, err)
	}
}

// luma measures the picture of the source; nil without a picture or when it fails (source.json goes without it).
func (p *Preparer) luma(ctx context.Context, path string, info *ffmpeg.MediaInfo) *ffmpeg.Luma {
	if !info.HasVideo || info.Duration <= 0 {
		return nil
	}

	moments := make([]float64, 0, len(lumaMoments))
	for _, share := range lumaMoments {
		moments = append(moments, info.Duration*share)
	}

	luma, err := p.media.MeanLuma(ctx, path, moments, info.HDR(), noZoom)
	if err != nil {
		p.log.WarnContext(ctx, "reel: failed to measure the luma of the source", "error", err)

		return nil
	}

	return &luma
}
