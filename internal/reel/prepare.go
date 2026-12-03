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

// ErrEmptyArgument: a required argument of Prepare is empty.
var ErrEmptyArgument = errors.New("empty argument")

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

// Prepare transcribes and measures the source into data.Dir (created if missing).
func (p *Preparer) Prepare(ctx context.Context, data *PrepareData) (*PrepareResult, error) {
	if data.Source == "" || data.Dir == "" {
		return nil, fmt.Errorf("failed to prepare the source: %w", ErrEmptyArgument)
	}

	if err := os.MkdirAll(data.Dir, DirMode); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", data.Dir, err)
	}

	// The probe first: a file ffmpeg cannot read fails before Whisper is paid for.
	info, err := p.media.Probe(ctx, data.Source)
	if err != nil {
		return nil, fmt.Errorf("failed to probe the source: %w", err)
	}

	result, err := p.speech.Transcribe(ctx, transcription.TranscribeData{Path: data.Source, Language: data.Language})
	if err != nil {
		return nil, fmt.Errorf("failed to transcribe the source: %w", err)
	}

	measured, err := p.media.AudioLevels(ctx, data.Source)
	if err != nil {
		return nil, fmt.Errorf("failed to measure the sound levels: %w", err)
	}

	transcript, levels := NewTranscript(result), NewLevels(measured)
	source := NewSource(&info, p.luma(ctx, data.Source, &info))

	out := &PrepareResult{
		Words: len(transcript.Words), Duration: transcript.Duration, Contrast: levels.Contrast,
		Files: []string{
			filepath.Join(data.Dir, TranscriptFile), filepath.Join(data.Dir, LevelsFile), filepath.Join(data.Dir, SourceFile),
		},
	}

	for i, v := range []any{transcript, levels, source} {
		if err := Save(out.Files[i], v); err != nil {
			return nil, err
		}
	}

	p.log.InfoContext(ctx, "reel: source prepared", "words", out.Words, "duration", out.Duration,
		"contrast", out.Contrast, "dir", data.Dir)

	return out, nil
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
