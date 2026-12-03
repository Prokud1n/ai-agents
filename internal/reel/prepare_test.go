package reel

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/providers/whisper"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

const (
	requireFFmpegEnv = "FFMPEG_TESTS_REQUIRED"
	testSource       = "src.mp4"
)

func requireFFmpeg(t *testing.T) {
	t.Helper()

	_, ffmpegErr := exec.LookPath("ffmpeg")
	_, ffprobeErr := exec.LookPath("ffprobe")

	if ffmpegErr == nil && ffprobeErr == nil {
		return
	}

	if os.Getenv(requireFFmpegEnv) != "" {
		t.Fatalf("ffmpeg/ffprobe not found in PATH: %v, %v", ffmpegErr, ffprobeErr)
	}

	t.Skip("ffmpeg/ffprobe not found in PATH")
}

// fakeWhisper stands for the Whisper API: it hears the words it was given (synthetic, in its own words) in the
// uploaded audio.
type fakeWhisper struct {
	words    []whisper.Word
	duration float64
	calls    int
}

func (*fakeWhisper) CheckAPIKey() error {
	return nil
}

func (f *fakeWhisper) Transcribe(context.Context, whisper.TranscribeData) (*whisper.Transcript, error) {
	f.calls++

	texts := make([]string, 0, len(f.words))
	for _, w := range f.words {
		texts = append(texts, w.Word)
	}

	text := strings.Join(texts, " ")

	return &whisper.Transcript{
		Language: "russian", Duration: f.duration, Text: text, Words: f.words,
		Segments: []whisper.Segment{{Start: 0, End: f.duration, Text: text}},
	}, nil
}

// generateToneVideo writes a vertical clip where a tone sounds during every word and the rest is silence.
func generateToneVideo(t *testing.T, path string, words []whisper.Word, duration float64) {
	t.Helper()

	format := func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

	spans := make([]string, 0, len(words))
	for _, w := range words {
		spans = append(spans, `between(t\,`+format(w.Start)+`\,`+format(w.End)+`)`)
	}

	d := format(duration)
	audio := "aevalsrc=if(" + strings.Join(spans, "+") + `\,0.5*sin(2*PI*440*t)\,0):s=48000:d=` + d
	video := "testsrc=duration=" + d + ":size=180x320:rate=30"

	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", audio, "-f", "lavfi", "-i", video, "-c:v", "mpeg4", "-c:a", "aac", "-shortest", path)

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestPrepareWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	const duration = 6.0

	words := []whisper.Word{
		{Word: "проверка", Start: 0.5, End: 1.2}, {Word: "звука", Start: 1.4, End: 2.0},
		{Word: "и", Start: 3.0, End: 3.2}, {Word: "картинки", Start: 3.4, End: 4.3},
	}

	dir := t.TempDir()
	src := filepath.Join(dir, testSource)
	generateToneVideo(t, src, words, duration)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner := ffmpeg.NewRunner(&config.FFmpeg{Timeout: 2 * time.Minute})
	speech := &fakeWhisper{words: words, duration: duration}
	transcriber := transcription.NewService(runner, speech, &config.Whisper{Language: langRU},
		&config.Transcription{SilenceNoiseDB: -30, SilenceMinDuration: 500 * time.Millisecond}, log)

	out := filepath.Join(dir, "run")
	result, err := NewPreparer(transcriber, runner, log).Prepare(t.Context(), &PrepareData{Source: src, Dir: out})
	require.NoError(t, err)

	assert.Equal(t, 1, speech.calls)
	assert.Equal(t, 4, result.Words)
	assert.True(t, result.Contrast, "a tone over silence")
	assert.Equal(t, []string{
		filepath.Join(out, TranscriptFile), filepath.Join(out, LevelsFile), filepath.Join(out, SourceFile),
	}, result.Files)

	for _, f := range result.Files {
		info, err := os.Stat(f)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(FileMode), info.Mode().Perm(), f)
	}

	transcript, err := Load[Transcript](result.Files[0])
	require.NoError(t, err)
	require.Len(t, transcript.Words, len(words))
	assert.Equal(t, Word{ID: w3, Word: "картинки", Start: 3.4, End: 4.3, Segment: 0}, transcript.Words[3])
	assert.Equal(t, langRU, transcript.Language)
	require.NotNil(t, transcript.Loudness, "the loudness of the source is measured on the way")

	levels, err := Load[Levels](result.Files[1])
	require.NoError(t, err)
	assert.InDelta(t, ffmpeg.LevelWindow, levels.Window, 1e-9)
	assert.InDelta(t, duration/ffmpeg.LevelWindow, float64(len(levels.DB)), 2)
	assert.True(t, levels.Contrast)
	assert.Greater(t, levels.Threshold, levels.Floor)
	assert.Less(t, levels.Threshold, levels.Loud)
	assert.Greater(t, levels.DB[int(0.8/ffmpeg.LevelWindow)], levels.Threshold, "the tone of a word is speech")
	assert.Less(t, levels.DB[int(2.5/ffmpeg.LevelWindow)], levels.Threshold, "a pause is not")

	_, err = NewPreparer(transcriber, runner, log).Prepare(t.Context(), &PrepareData{Source: src, Dir: out})
	require.ErrorIs(t, err, ErrTranscriptExists, "the ids of the words are kept for all the rounds")
	assert.Equal(t, 1, speech.calls, "Whisper is not paid for again")

	_, err = NewPreparer(transcriber, runner, log).Prepare(t.Context(), &PrepareData{Source: src, Dir: out, Force: true})
	require.NoError(t, err)
	assert.Equal(t, 2, speech.calls)

	assertSource(t, result.Files[2], duration)
}

// assertSource checks source.json of the synthetic clip.
func assertSource(t *testing.T, path string, duration float64) {
	t.Helper()

	source, err := Load[Source](path)
	require.NoError(t, err)
	assert.Equal(t, 180, source.Width)
	assert.Equal(t, 320, source.Height)
	assert.Equal(t, fps30, source.FPS)
	assert.InDelta(t, duration, source.Duration, 0.1)
	assert.True(t, source.HasAudio)
	assert.False(t, source.HDR)
	require.NotNil(t, source.Luma)
	assert.Positive(t, source.Luma.Mean)
}

// failingMedia fails the probe (or, with levelsFail, the sound levels): Whisper must not be called then.
type failingMedia struct {
	mediaAnalyzer

	levelsFail bool
}

var (
	errProbe  = errors.New("probe failed")
	errLevels = errors.New("levels failed")
)

func (m failingMedia) Probe(context.Context, string) (ffmpeg.MediaInfo, error) {
	if m.levelsFail {
		return ffmpeg.MediaInfo{Duration: 1, HasAudio: true}, nil
	}

	return ffmpeg.MediaInfo{}, errProbe
}

func (failingMedia) AudioLevels(context.Context, string) (*ffmpeg.Levels, error) {
	return nil, errLevels
}

type countingSpeech struct {
	calls int
}

func (c *countingSpeech) Transcribe(context.Context, transcription.TranscribeData) (*transcription.Result, error) {
	c.calls++

	return &transcription.Result{}, nil
}

func TestPrepareFailsBeforeWhisper(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	prepared := t.TempDir()
	require.NoError(t, Save(filepath.Join(prepared, TranscriptFile), &Transcript{}))
	require.NoError(t, Save(filepath.Join(prepared, LevelsFile), &Levels{}))
	require.NoError(t, Save(filepath.Join(prepared, SourceFile), &Source{}))

	tests := []struct {
		name        string
		input       PrepareData
		media       failingMedia
		expectedErr error
	}{
		{name: "no source", input: PrepareData{Dir: t.TempDir()}, expectedErr: ErrEmptyArgument},
		{name: "no dir", input: PrepareData{Source: testSource}, expectedErr: ErrEmptyArgument},
		{name: "probe fails", input: PrepareData{Source: testSource, Dir: t.TempDir()}, expectedErr: errProbe},
		{
			name: "sound levels fail", input: PrepareData{Source: testSource, Dir: t.TempDir()},
			media: failingMedia{levelsFail: true}, expectedErr: errLevels,
		},
		{name: "all prepared", input: PrepareData{Source: testSource, Dir: prepared}, expectedErr: ErrTranscriptExists},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			speech := &countingSpeech{}

			_, err := NewPreparer(speech, tt.media, log).Prepare(t.Context(), &tt.input)

			require.ErrorIs(t, err, tt.expectedErr)
			assert.Zero(t, speech.calls)
		})
	}
}

// okMedia measures a synthetic source and counts the measurements of the sound.
type okMedia struct {
	levelsCalls int
}

func (*okMedia) Probe(context.Context, string) (ffmpeg.MediaInfo, error) {
	return ffmpeg.MediaInfo{Duration: 2, HasVideo: true, HasAudio: true, Width: 1080, Height: 1920}, nil
}

func (m *okMedia) AudioLevels(context.Context, string) (*ffmpeg.Levels, error) {
	m.levelsCalls++

	return &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: []float64{-60, -20}}, nil
}

func (*okMedia) MeanLuma(context.Context, string, []float64, bool, float64) (ffmpeg.Luma, error) {
	return ffmpeg.Luma{Mean: 100, Top: 90, Bottom: 110}, nil
}

func TestPrepareReusesTranscript(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	kept := NewTranscript(&transcription.Result{
		Language: langRU, Duration: 2, Words: []transcription.Word{{Word: "раз", Start: 0.2, End: 0.6}},
	})

	tests := []struct {
		name        string
		levels      bool
		force       bool
		levelsCalls int
		speechCalls int
	}{
		{name: "only the transcript: levels and source are made", levelsCalls: 1},
		{name: "the transcript and the levels: the source is made", levels: true},
		{name: "force: everything again", levels: true, force: true, levelsCalls: 1, speechCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			require.NoError(t, Save(filepath.Join(dir, TranscriptFile), kept))

			if tt.levels {
				require.NoError(t, Save(filepath.Join(dir, LevelsFile), &Levels{Window: ffmpeg.LevelWindow, Contrast: true}))
			}

			media, speech := &okMedia{}, &countingSpeech{}

			result, err := NewPreparer(speech, media, log).Prepare(t.Context(),
				&PrepareData{Source: testSource, Dir: dir, Force: tt.force})
			require.NoError(t, err)

			assert.Equal(t, tt.speechCalls, speech.calls)
			assert.Equal(t, tt.levelsCalls, media.levelsCalls)
			assert.Equal(t, !tt.force, result.Reused)

			for _, f := range result.Files {
				assert.FileExists(t, f)
			}

			if !tt.force {
				transcript, err := Load[Transcript](result.Files[0])
				require.NoError(t, err)
				assert.Equal(t, kept, transcript, "the ids stay")
				assert.Equal(t, 1, result.Words)
			}
		})
	}
}
