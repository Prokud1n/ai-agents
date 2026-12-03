package reel

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// testFontsDir is assets/fonts from the package directory.
var testFontsDir = filepath.Join("..", "..", "assets", "fonts")

func newTestFramer() *Framer {
	return NewFramer(ffmpeg.NewRunner(&config.FFmpeg{}), &config.Subtitles{FontsDir: testFontsDir}, discardLog())
}

// assertSheet checks the size of a sheet of n frames in cols columns.
func assertSheet(t *testing.T, path string, n, cols int) {
	t.Helper()

	f, err := os.Open(filepath.Clean(path))
	require.NoError(t, err)

	defer f.Close()

	cfg, err := png.DecodeConfig(f)
	require.NoError(t, err)

	l := layoutSheet(n, cols)
	assert.Equal(t, l.Width, cfg.Width, filepath.Base(path))
	assert.Equal(t, l.Height, cfg.Height, filepath.Base(path))
	assert.LessOrEqual(t, cfg.Width, MaxSheetWidth)
}

func TestFramesOfRoundWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	round := writeRound(t, true)

	result, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: round, At: []float64{1.5, 3.9, 10}})
	require.NoError(t, err)

	frames := filepath.Join(round, FramesDir)
	assert.Equal(t, []string{
		filepath.Join(frames, "joints.png"), filepath.Join(frames, "text.png"),
		filepath.Join(frames, "overview.png"), filepath.Join(frames, "extra.png"),
	}, result.Sheets)

	assertSheet(t, result.Sheets[0], 4, evenColumns()) // two joints, a pair each
	assertSheet(t, result.Sheets[1], 4, MaxColumns())  // the hook, a title, the first and the last subtitle
	assertSheet(t, result.Sheets[2], 1, MaxColumns())  // every 4 s of 4 s
	assertSheet(t, result.Sheets[3], 3, MaxColumns())  // past the end: the last frame
	assert.Empty(t, missingFrames(result.Warnings), "every frame was taken")
}

func TestFramesOfSourceWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	run := t.TempDir()
	generateToneVideo(t, filepath.Join(run, testSource), roundWords, roundDuration)

	result, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: run, At: []float64{1.5, 3}})
	require.NoError(t, err)

	require.Equal(t, []string{filepath.Join(run, LookDir, "frames-1.5.png")}, result.Sheets)
	assertSheet(t, result.Sheets[0], 2, MaxColumns())
	assert.NoDirExists(t, filepath.Join(run, FramesDir))

	_, err = newTestFramer().Frames(t.Context(), &FramesData{Dir: run})
	require.ErrorIs(t, err, ErrNoMoments)
}

func TestFramesWithoutVideo(t *testing.T) {
	t.Parallel()

	_, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: t.TempDir(), At: []float64{1}})

	require.ErrorIs(t, err, ErrNoSource)
}

// missingFrames are the warnings of frames that could not be taken.
func missingFrames(warnings []string) []string {
	var out []string

	for _, w := range warnings {
		if strings.HasPrefix(w, "no frame at") {
			out = append(out, w)
		}
	}

	return out
}
