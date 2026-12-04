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
	// ErrTranscriptExists: the source directory is prepared already; Force replaces it (new ids).
	ErrTranscriptExists = errors.New(
		"transcript.json, levels.json and source.json exist already: the word ids are used by the cuts, -force to replace them")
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
// unless data.Force: the ids of its words are what the cuts of all the rounds refer to. Then only the missing
// levels.json and source.json are made (without Whisper); with all three there it fails with ErrTranscriptExists. The
// cheap steps that can fail on a bad file go before Whisper, and transcript.json is saved right after it, so a later
// failure does not lose a paid transcription.
func (p *Preparer) Prepare(ctx context.Context, data *PrepareData) (*PrepareResult, error) {
	if data.Source == "" || data.Dir == "" {
		return nil, fmt.Errorf("failed to prepare the source: %w", ErrEmptyArgument)
	}

	files := []string{
		filepath.Join(data.Dir, TranscriptFile), filepath.Join(data.Dir, LevelsFile), filepath.Join(data.Dir, SourceFile),
	}

	have, err := existing(files)
	if err != nil {
		return nil, err
	}

	reuse := have[0] && !data.Force
	if reuse && have[1] && have[2] {
		return nil, fmt.Errorf("failed to prepare the source: %s: %w", files[0], ErrTranscriptExists)
	}

	if err := os.MkdirAll(data.Dir, DirMode); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", data.Dir, err)
	}

	info, err := p.media.Probe(ctx, data.Source)
	if err != nil {
		return nil, fmt.Errorf("failed to probe the source: %w", err)
	}

	levels, err := p.levels(ctx, data.Source, files[1], reuse && have[1])
	if err != nil {
		return nil, err
	}

	transcript, err := p.transcript(ctx, data, files[0], reuse)
	if err != nil {
		return nil, err
	}

	if err := p.source(ctx, data.Source, files[2], &info, reuse && have[2]); err != nil {
		return nil, err
	}

	out := &PrepareResult{
		Words: len(transcript.Words), Duration: transcript.Duration, Contrast: levels.Contrast, Files: files, Reused: reuse,
	}

	p.log.InfoContext(ctx, "reel: source prepared", "words", out.Words, "duration", out.Duration,
		"contrast", out.Contrast, "reused_transcript", reuse, "dir", data.Dir)

	return out, nil
}

// levels measures the sound into levels.json, or reads it (reuse).
func (p *Preparer) levels(ctx context.Context, src, path string, reuse bool) (*Levels, error) {
	if reuse {
		return Load[Levels](path)
	}

	measured, err := p.media.AudioLevels(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("failed to measure the sound levels: %w", err)
	}

	levels := NewLevels(measured)
	if err := Save(path, levels); err != nil {
		return nil, err
	}

	return levels, nil
}

// transcript transcribes the source into transcript.json, or reads it (reuse: Whisper is not called).
func (p *Preparer) transcript(ctx context.Context, data *PrepareData, path string, reuse bool) (*Transcript, error) {
	if reuse {
		return Load[Transcript](path)
	}

	result, err := p.speech.Transcribe(ctx, transcription.TranscribeData{Path: data.Source, Language: data.Language})
	if err != nil {
		return nil, fmt.Errorf("failed to transcribe the source: %w", err)
	}

	transcript := NewTranscript(result)
	if err := Save(path, transcript); err != nil {
		return nil, err
	}

	return transcript, nil
}

// source writes source.json of the probe and the luma, unless keep.
func (p *Preparer) source(ctx context.Context, src, path string, info *ffmpeg.MediaInfo, keep bool) error {
	if keep {
		return nil
	}

	return Save(path, NewSource(info, p.luma(ctx, src, info)))
}

// existing reports which of the files exist.
func existing(files []string) ([]bool, error) {
	have := make([]bool, 0, len(files))

	for _, f := range files {
		_, err := os.Stat(f)

		switch {
		case err == nil:
			have = append(have, true)
		case errors.Is(err, os.ErrNotExist):
			have = append(have, false)
		default:
			return nil, fmt.Errorf("failed to check %s: %w", f, err)
		}
	}

	return have, nil
}

// luma measures the picture of the source; nil without a picture or when it fails (source.json goes without it).
func (p *Preparer) luma(ctx context.Context, path string, info *ffmpeg.MediaInfo) *ffmpeg.Luma {
	if !info.HasVideo || info.Duration <= 0 {
		return nil
	}

	luma, err := measureLuma(ctx, p.media, path, info, noZoom)
	if err != nil {
		p.log.WarnContext(ctx, "reel: failed to measure the luma of the source", "error", err)

		return nil
	}

	return luma
}

// lumaMeter measures the luma of a picture (ffmpeg.Runner.MeanLuma).
type lumaMeter interface {
	MeanLuma(ctx context.Context, path string, moments []float64, toneMap bool, zoom float64) (ffmpeg.Luma, error)
}

// errNoDuration: the source has no duration to take the moments of the luma in.
var errNoDuration = errors.New("the duration of the source is unknown")

// measureLuma is the luma of the source at lumaMoments of it (with the window of the zoom over 1: Luma.Zoomed).
func measureLuma(
	ctx context.Context,
	m lumaMeter,
	path string,
	info *ffmpeg.MediaInfo,
	zoom float64,
) (*ffmpeg.Luma, error) {
	if info.Duration <= 0 {
		return nil, fmt.Errorf("failed to measure the luma of %s: %w", path, errNoDuration)
	}

	moments := make([]float64, 0, len(lumaMoments))
	for _, share := range lumaMoments {
		moments = append(moments, info.Duration*share)
	}

	luma, err := m.MeanLuma(ctx, path, moments, info.HDR(), zoom)
	if err != nil {
		return nil, fmt.Errorf("failed to measure the luma of %s: %w", path, err)
	}

	return &luma, nil
}
