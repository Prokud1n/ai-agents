package ffmpeg

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMajorVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{name: "alpine", input: "ffmpeg version 8.1.3 Copyright (c) 2000-2026 the FFmpeg developers\nbuilt with gcc", expected: 8},
		{name: "ubuntu", input: "ffmpeg version 6.1.1-3ubuntu5 Copyright (c) 2000-2023", expected: 6},
		{name: "release tag", input: "ffmpeg version n7.0 Copyright", expected: 7},
		{name: "git build", input: "ffmpeg version N-112345-gabcdef Copyright", expected: developmentMajor},
		{name: "unreadable", input: "something else", expected: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, parseMajorVersion(tt.input))
		})
	}
}

func TestParseProbe(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		expected  MediaInfo
		expectErr bool
	}{
		{
			name: "phone video",
			input: `{"streams":[{"codec_type":"video","r_frame_rate":"30/1","avg_frame_rate":"30000/1001","start_time":"0.000000"},
				{"codec_type":"audio","r_frame_rate":"0/0","avg_frame_rate":"0/0","start_time":"0.078000"},
				{"codec_type":"data","start_time":"N/A"}],"format":{"duration":"61.500000","start_time":"0.020000"}}`,
			expected: MediaInfo{
				Duration: 61.5, HasVideo: true, HasAudio: true, AudioStart: 0.078, FormatStart: 0.02,
				AvgFrameRate: Rational{Num: 30000, Den: 1001}, RealFrameRate: Rational{Num: 30, Den: 1},
			},
		},
		{
			name:  "no audio",
			input: `{"streams":[{"codec_type":"video","r_frame_rate":"25/1","avg_frame_rate":"25/1"}],"format":{"duration":"2"}}`,
			expected: MediaInfo{
				Duration: 2, HasVideo: true, AvgFrameRate: Rational{Num: 25, Den: 1}, RealFrameRate: Rational{Num: 25, Den: 1},
			},
		},
		{
			name: "iPhone HDR (HLG)",
			input: `{"streams":[{"codec_type":"video","r_frame_rate":"30/1","avg_frame_rate":"30/1",` +
				`"color_transfer":"arib-std-b67","color_primaries":"bt2020"}],"format":{"duration":"3"}}`,
			expected: MediaInfo{
				Duration: 3, HasVideo: true, AvgFrameRate: Rational{Num: 30, Den: 1}, RealFrameRate: Rational{Num: 30, Den: 1},
				ColorTransfer: "arib-std-b67", ColorPrimaries: "bt2020",
			},
		},
		{
			name: "iPhone portrait stored on its side (the display matrix)",
			input: `{"streams":[{"codec_type":"video","r_frame_rate":"30/1","avg_frame_rate":"30/1","width":1920,` +
				`"height":1080,"side_data_list":[{"side_data_type":"Display Matrix","rotation":-90}]}],"format":{"duration":"3"}}`,
			expected: MediaInfo{
				Duration: 3, HasVideo: true, AvgFrameRate: Rational{Num: 30, Den: 1}, RealFrameRate: Rational{Num: 30, Den: 1},
				Width: 1920, Height: 1080, Rotation: -90,
			},
		},
		{
			name: "the old rotate tag",
			input: `{"streams":[{"codec_type":"video","r_frame_rate":"30/1","avg_frame_rate":"30/1","width":1920,` +
				`"height":1080,"tags":{"rotate":"90"}}],"format":{"duration":"3"}}`,
			expected: MediaInfo{
				Duration: 3, HasVideo: true, AvgFrameRate: Rational{Num: 30, Den: 1}, RealFrameRate: Rational{Num: 30, Den: 1},
				Width: 1920, Height: 1080, Rotation: 90,
			},
		},
		{name: "no duration", input: `{"streams":[],"format":{}}`, expectErr: true},
		{name: "not json", input: "oops", expectErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseProbe(tt.input)
			if tt.expectErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// TestMediaInfoDisplayAspect: a quarter turn swaps the width and the height of the picture as shown.
func TestMediaInfoDisplayAspect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		info     MediaInfo
		expected float64
	}{
		{name: "vertical", info: MediaInfo{Width: 1080, Height: 1920}, expected: 0.5625},
		{name: "horizontal", info: MediaInfo{Width: 1920, Height: 1080}, expected: 1920.0 / 1080},
		{name: "on its side, -90", info: MediaInfo{Width: 1920, Height: 1080, Rotation: -90}, expected: 0.5625},
		{name: "on its side, 270", info: MediaInfo{Width: 1920, Height: 1080, Rotation: 270}, expected: 0.5625},
		{name: "upside down", info: MediaInfo{Width: 1080, Height: 1920, Rotation: 180}, expected: 0.5625},
		{name: "unknown", info: MediaInfo{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, tt.info.DisplayAspect(), 1e-9)
		})
	}
}

// TestRunnerProbeRotation: ffprobe reads the display matrix of a video stored on its side.
func TestRunnerProbeRotation(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	ctx := t.Context()
	r := newTestRunner(time.Minute)
	dir := t.TempDir()
	plain, turned := filepath.Join(dir, "plain.mp4"), filepath.Join(dir, "turned.mp4")

	_, err := r.run(ctx, r.ffmpegPath, concat(commonArgs(), lavfiInput("testsrc=size=320x180:rate=30:duration=1"),
		[]string{videoCodecFlag, videoCodec, pixFmtFlag, videoPixFmt, plain}), nil)
	require.NoError(t, err)

	_, err = r.run(ctx, r.ffmpegPath, concat(commonArgs(), []string{"-display_rotation", "90", inputFlag, plain,
		"-c", "copy", turned}), nil)
	require.NoError(t, err)

	info, err := r.Probe(ctx, turned)
	require.NoError(t, err)
	t.Logf("probe rotation: %d×%d, rotation %d, display aspect %.4f", info.Width, info.Height, info.Rotation,
		info.DisplayAspect())
	assert.Contains(t, []int{90, -90}, info.Rotation, "the sign of the display matrix differs between versions")
	assert.InDelta(t, 180.0/320, info.DisplayAspect(), 1e-9)

	info, err = r.Probe(ctx, plain)
	require.NoError(t, err)
	assert.Zero(t, info.Rotation)
}

func TestMediaInfoHDR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{name: "HLG", input: "arib-std-b67", expected: true},
		{name: "PQ", input: "smpte2084", expected: true},
		{name: "SDR", input: "bt709"},
		{name: "untagged", input: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info := MediaInfo{ColorTransfer: tt.input}
			assert.Equal(t, tt.expected, info.HDR())
		})
	}
}

func TestParseRational(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		expected  Rational
		expectErr bool
	}{
		{name: "ntsc", input: "30000/1001\n", expected: Rational{Num: 30000, Den: 1001}},
		{name: "integer rational", input: "30/1", expected: Rational{Num: 30, Den: 1}},
		{name: "plain number", input: "25", expected: Rational{Num: 25, Den: 1}},
		{name: "unknown", input: "0/0", expected: Rational{}},
		{name: "no video stream", input: "", expected: Rational{}},
		{name: "garbage", input: "abc/1", expectErr: true},
		{name: "fraction", input: "29.97", expectErr: true},
		{name: "negative", input: "-30/1", expectErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseRational(tt.input)
			if tt.expectErr {
				require.ErrorIs(t, err, errBadFrameRate)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestRationalFloat(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 29.97003, Rational{Num: 30000, Den: 1001}.Float(), 1e-5)
	assert.InDelta(t, 0.0, Rational{}.Float(), 0)
	assert.Equal(t, "30000/1001", Rational{Num: 30000, Den: 1001}.String())
}

func TestHeadBuffer(t *testing.T) {
	t.Parallel()

	b := newHeadBuffer(8)
	for _, part := range []string{"ffmpeg ", "version 8.1", " and kilobytes of configuration"} {
		n, err := b.Write([]byte(part))
		require.NoError(t, err)
		assert.Len(t, part, n)
	}

	assert.Equal(t, "ffmpeg v", b.String())
}

// probeStreams returns "codec,width,height" lines of the streams of a file.
func probeStreams(t *testing.T, r *Runner, path string) string {
	t.Helper()

	in, err := localFile(path)
	require.NoError(t, err)

	out, err := r.run(t.Context(), r.ffprobePath, probeEntriesArgs(in, "stream=codec_name,width,height", "csv=p=0"), nil)
	require.NoError(t, err)

	return strings.TrimSpace(out)
}
