package reel

import (
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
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

// readSheet decodes a sheet and checks its size for n frames.
func readSheet(t *testing.T, path string, n int) image.Image {
	t.Helper()

	f, err := os.Open(filepath.Clean(path))
	require.NoError(t, err)

	defer f.Close()

	img, err := png.Decode(f)
	require.NoError(t, err)

	l := layoutSheet(n)
	assert.Equal(t, l.Width, img.Bounds().Dx(), filepath.Base(path))
	assert.Equal(t, l.Height, img.Bounds().Dy(), filepath.Base(path))
	assert.LessOrEqual(t, img.Bounds().Dx(), MaxSheetWidth)

	return img
}

// ffmpegOK runs a command that makes a synthetic video.
func ffmpegOK(t *testing.T, cmd *exec.Cmd) {
	t.Helper()

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// makeJointVideo writes 2 s of red and 2 s of blue, a joint between them at 2 s.
func makeJointVideo(t *testing.T, path string) {
	t.Helper()

	ffmpegOK(t, exec.CommandContext(t.Context(), "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=red:s=180x320:r=30:d=2", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=30:d=2",
		"-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]", "-map", "[v]", "-c:v", "mpeg4", "-q:v", "2", path))
}

// makeSourceVideo writes a red landscape 320×180 picture, stored on its side (shown upright) if turned.
func makeSourceVideo(t *testing.T, path string, turned bool) {
	t.Helper()

	plain := filepath.Join(t.TempDir(), "plain.mp4")
	ffmpegOK(t, exec.CommandContext(t.Context(), "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=red:s=320x180:r=30:d=1", "-c:v", "mpeg4", "-q:v", "2", plain))

	rotation := "0"
	if turned {
		rotation = "90"
	}

	ffmpegOK(t, exec.CommandContext(t.Context(), "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-display_rotation", rotation, "-i", plain, "-c", "copy", path))
}

// hasDrawtext: the ffmpeg of the test draws captions.
func hasDrawtext(t *testing.T) bool {
	t.Helper()

	ok, err := ffmpeg.NewRunner(&config.FFmpeg{}).HasFilter(t.Context(), drawtextFilter)
	require.NoError(t, err)

	return ok
}

func TestFramesOfRoundWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	round := writeRound(t, true)
	framer := newTestFramer()

	result, err := framer.Frames(t.Context(), &FramesData{Dir: round, At: []float64{1.5, 3.9, 10}})
	require.NoError(t, err)

	frames := filepath.Join(round, FramesDir)
	assert.Equal(t, []string{
		filepath.Join(frames, "joints.png"), filepath.Join(frames, "text.png"),
		filepath.Join(frames, "overview.png"), filepath.Join(frames, "extra.png"),
	}, result.Sheets)

	readSheet(t, result.Sheets[0], 4) // two joints, a pair each
	readSheet(t, result.Sheets[1], 4) // the hook, a title, the first and the last subtitle
	readSheet(t, result.Sheets[2], 1) // every 4 s of 4 s
	readSheet(t, result.Sheets[3], 3) // 10 s is past the end: the last frame

	require.NotEmpty(t, result.Warnings)
	assert.Contains(t, result.Warnings[len(result.Warnings)-1], "10.00 s is past the end")

	if hasDrawtext(t) {
		assert.Len(t, result.Warnings, 1, "captions drawn, every frame taken: only the moment past the end")
	}

	again, err := framer.Frames(t.Context(), &FramesData{Dir: round, At: []float64{2}})
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(frames, "extra.png")}, again.Sheets, "the other sheets are there already")
}

func TestFramesCaptionsWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	if !hasDrawtext(t) {
		t.Skip("ffmpeg without drawtext")
	}

	round := writeRound(t, true)

	result, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: round})
	require.NoError(t, err)
	assert.Empty(t, result.Warnings, "drawtext and the font are there: the captions are drawn")
}

// red is a pixel of the red half of the joint video, blue of the blue one.
func isRed(c [3]uint32) bool  { return c[0] > 150 && c[2] < 100 }
func isBlue(c [3]uint32) bool { return c[2] > 150 && c[0] < 100 }

// pixel is the 8-bit RGB of the point of the frame i of a sheet.
func pixel(img image.Image, l sheetLayout, i, x, y int) [3]uint32 {
	at := l.cell(i)
	r, g, b, _ := img.At(at.X+x, at.Y+y).RGBA()

	return [3]uint32{r >> 8, g >> 8, b >> 8}
}

func TestFramesJointSidesWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	round := t.TempDir()
	makeJointVideo(t, filepath.Join(round, ReelFile))
	require.NoError(t, Save(filepath.Join(round, TimelineFile), &Timeline{
		Duration: 4, FPS: "30/1", Joints: []TimelineJoint{{ReelTime: 2, SrcBefore: 2, SrcAfter: 10, Kind: CutJointKind}},
	}))

	result, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: round})
	require.NoError(t, err)
	require.NotEmpty(t, result.Sheets)

	img := readSheet(t, result.Sheets[0], 2)
	l := layoutSheet(2)

	before, after := pixel(img, l, 0, FrameWidth/2, FrameHeight/4), pixel(img, l, 1, FrameWidth/2, FrameHeight/4)
	assert.True(t, isRed(before), "the frame before the joint: %v", before)
	assert.True(t, isBlue(after), "the first frame after the joint: %v", after)
}

func TestFramesOfSourceWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	run := t.TempDir()
	generateToneVideo(t, filepath.Join(run, testSource), roundWords, roundDuration)

	result, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: run, At: []float64{1.5, 3}})
	require.NoError(t, err)

	require.Equal(t, []string{filepath.Join(run, LookDir, "frames-1.5.png")}, result.Sheets)
	readSheet(t, result.Sheets[0], 2)
	assert.NoDirExists(t, filepath.Join(run, FramesDir))

	_, err = newTestFramer().Frames(t.Context(), &FramesData{Dir: run})
	require.ErrorIs(t, err, ErrNoMoments)
}

func TestFramesOfRotatedSourceWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	tests := []struct {
		name   string
		turned bool
		filled bool
	}{
		{name: "stored on its side, shown upright: fills the frame", turned: true, filled: true},
		{name: "landscape: padded above and below"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			run := t.TempDir()
			makeSourceVideo(t, filepath.Join(run, testSource), tt.turned)

			result, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: run, At: []float64{0.5}})
			require.NoError(t, err)
			require.Len(t, result.Sheets, 1)

			img := readSheet(t, result.Sheets[0], 1)
			top := pixel(img, layoutSheet(1), 0, FrameWidth/2, FrameHeight/10)
			assert.Equal(t, tt.filled, isRed(top), "the top of the frame: %v", top)
		})
	}
}

func TestFramesWithoutVideo(t *testing.T) {
	t.Parallel()

	_, err := newTestFramer().Frames(t.Context(), &FramesData{Dir: t.TempDir(), At: []float64{1}})

	require.ErrorIs(t, err, ErrNoSource)
}
