package subtitles

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// requireFFmpegEnv makes the test fail instead of skipping when ffmpeg is missing (set in CI).
const requireFFmpegEnv = "FFMPEG_TESTS_REQUIRED"

const reelSize = "1080x1920"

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

// testFontsDir is SUBTITLES_FONTS_DIR when set (the media image: /app/fonts), otherwise the repository fonts.
func testFontsDir() string {
	if dir := os.Getenv("SUBTITLES_FONTS_DIR"); dir != "" {
		return dir
	}

	return repoFontsDir
}

// runTool runs ffmpeg or ffprobe and returns its stdout; stderr goes into the failure message.
func runTool(ctx context.Context, t *testing.T, name string, args ...string) []byte {
	t.Helper()

	cmd := exec.CommandContext(ctx, name, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	require.NoError(t, cmd.Run(), stderr.String())

	return stdout.Bytes()
}

// grayFrame decodes one frame at the given second as 8-bit gray pixels, row by row.
func grayFrame(ctx context.Context, t *testing.T, path string, at float64) []byte {
	t.Helper()

	frame := runTool(ctx, t, "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error",
		"-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", path, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "gray", "-")
	require.Len(t, frame, FrameWidth*FrameHeight)

	return frame
}

const (
	wordOne = "раз"
	wordTwo = "два"
)

// area is a rectangle of the frame for the pixel checks: [x0, x1) × [y0, y1).
type area struct {
	x0, y0, x1, y1 int
}

// countPixels counts the pixels of the box the check accepts.
func countPixels(frame []byte, b area, check func(level byte) bool) int {
	n := 0

	for y := b.y0; y < b.y1; y++ {
		for x := b.x0; x < b.x1; x++ {
			if check(frame[y*FrameWidth+x]) {
				n++
			}
		}
	}

	return n
}

// Gray levels of the trainer's style on a dark gray clip: the background, the peach hook and headings (about 178),
// the white frame of the animation and the subtitles, any text.
const (
	trainerGray  = "0x303030" // 48
	peachLow     = 140
	peachHigh    = 210
	rowTolerance = 12
)

func isPeach(v byte) bool { return v >= peachLow && v <= peachHigh }
