package ffmpeg

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testFontName = "Manrope-Medium.ttf"

func TestHasFilter(t *testing.T) {
	t.Parallel()

	list := "Filters:\n  T.. = Timeline support\n ... abench            A->A       Benchmark part of a filtergraph.\n" +
		" T.C drawtext          V->V       Draw text on top of video frames using libfreetype library.\n"

	tests := []struct {
		name     string
		filter   string
		expected bool
	}{
		{name: "listed", filter: "drawtext", expected: true},
		{name: "a word of a description", filter: "Draw"},
		{name: "not listed", filter: "subtitles"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, hasFilter(list, tt.filter))
		})
	}
}

func TestFrameSeek(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		at, rate float64
		expected float64
	}{
		{name: "a quarter of a frame back", at: 1, rate: 25, expected: 0.99},
		{name: "inside a frame: its start", at: 1.03, rate: 25, expected: 0.99},
		{name: "a moment rounded down to milliseconds", at: 12.333, rate: 30, expected: 12.325},
		{name: "not before the start", at: 0.001, rate: 25, expected: 0},
		{name: "no frame rate", at: 2, expected: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, frameSeek(tt.at, tt.rate), 1e-9)
		})
	}
}

func TestFrameFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		input       FrameData
		contains    []string
		missing     []string
		expectedDir string
		expectedErr error
	}{
		{
			name:     "pad without a caption",
			input:    FrameData{Width: 360, Height: 640, Fit: PadFitMode, Caption: "1.00 s", FontDir: testFontsName},
			contains: []string{"scale=360:640:force_original_aspect_ratio=decrease", "pad=360:640"},
			missing:  []string{"drawtext"},
		},
		{
			name:  "crop, tone map and a caption",
			input: FrameData{Width: 360, Height: 640, Fit: CropFitMode, ToneMap: true, Caption: "12.31 s cut -1f", FontDir: testFontsName, FontName: testFontName},
			contains: []string{
				"crop=360:640", "tonemap=hable", "drawtext=fontfile=" + testFontName + ":text='12.31 s cut -1f'",
			},
			expectedDir: testFontsName,
		},
		{
			name:     "unsafe characters of a caption are dropped",
			input:    FrameData{Width: 360, Height: 640, Fit: PadFitMode, Caption: "a:b'c%{d}\\", FontName: testFontName},
			contains: []string{"text='abcd'"},
		},
		{
			name:        "a font path",
			input:       FrameData{Width: 360, Height: 640, Fit: PadFitMode, Caption: "x", FontName: "../x.ttf:y"},
			expectedErr: ErrInvalidFrame,
		},
		{name: "a bad fit", input: FrameData{Width: 360, Height: 640, Fit: "stretch"}, expectedErr: ErrInvalidFitMode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filter, dir, err := frameFilter(&tt.input)
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectedDir, dir)

			for _, s := range tt.contains {
				assert.Contains(t, filter, s)
			}

			for _, s := range tt.missing {
				assert.NotContains(t, filter, s)
			}
		})
	}
}

func TestRunnerFrameAndLoudness(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	ctx := t.Context()
	r := newTestRunner(time.Minute)
	path := filepath.Join(t.TempDir(), "clip.mp4")
	generateVideo(ctx, t, r, path, 5)

	loudness, err := r.MeasureLoudness(ctx, path)
	require.NoError(t, err)
	assert.InDelta(t, -10, loudness.Integrated, 3, "a tone at half the full scale")
	assert.Negative(t, loudness.TruePeak)

	ok, err := r.HasFilter(ctx, "ebur128")
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = r.HasFilter(ctx, "no_such_filter")
	require.NoError(t, err)
	assert.False(t, ok)

	data := &FrameData{Path: path, At: 1, Width: 360, Height: 640, Fit: PadFitMode, FrameRate: 10, Caption: "1.00 s"}

	drawtext, err := r.HasFilter(ctx, "drawtext")
	require.NoError(t, err)

	// The fonts of the repository; the media image runs the tests without them (the frame goes without a caption).
	fonts := filepath.Join("..", "..", "..", "assets", "fonts")
	if _, err := os.Stat(filepath.Join(fonts, testFontName)); err == nil && drawtext {
		data.FontDir, data.FontName = fonts, testFontName
	}

	frame, err := r.Frame(ctx, data)
	require.NoError(t, err)
	require.Len(t, frame, 360*640*rgbBytes)

	pixel := func(x, y int) []byte { return frame[(y*360+x)*rgbBytes : (y*360+x+1)*rgbBytes] }
	assert.Equal(t, []byte{0, 0, 0}, pixel(180, 20), "a landscape picture is padded above")
	assert.NotEqual(t, []byte{0, 0, 0}, pixel(180, 320), "the picture is in the middle")

	data.At = 60
	_, err = r.Frame(ctx, data)
	require.Error(t, err, "past the end")
	assert.Contains(t, err.Error(), "60")
}
