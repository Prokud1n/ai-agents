package ffmpeg

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// pcmCodec keeps the sound of a generated source exact.
	pcmCodec = "pcm_s16le"
	tenBit   = "yuv420p10le"
)

func TestGroupSegments(t *testing.T) {
	t.Parallel()

	rate30 := RenderOptions{FrameRate: Rational{Num: 30, Den: 1}, Offset: 0.1}

	tests := []struct {
		name     string
		input    []Segment
		opts     RenderOptions
		expected []inputGroup
	}{
		{
			name:     "one segment near the start: the whole source, read to the end",
			input:    []Segment{{Start: 1, End: 2}},
			opts:     rate30,
			expected: []inputGroup{{first: 0, last: 0, shift: 0.1}},
		},
		{
			name:  "one segment far into the source: seeked half a second (whole frames) before it",
			input: []Segment{{Start: 60.02, End: 62}},
			opts:  rate30,
			// The first frame at or before 60.02 is 1800 (60 s), 15 frames earlier is 59.5 s.
			expected: []inputGroup{{first: 0, last: 0, base: 59.5, seek: 59.6, length: 3}},
		},
		{
			name:  "close segments share an input, far ones get their own",
			input: []Segment{{Start: 0.5, End: 1}, {Start: 2, End: 3}, {Start: 10, End: 11}, {Start: 12, End: 13}},
			opts:  RenderOptions{FrameRate: Rational{Num: 25, Den: 1}},
			expected: []inputGroup{
				{first: 0, last: 1, length: 3.5},
				{first: 2, last: 3, base: 9.48, seek: 9.48, length: 4.02},
			},
		},
		{
			name:  "no frame rate: half a second before the segment",
			input: []Segment{{Start: 0, End: 1}, {Start: 8, End: 9}},
			opts:  RenderOptions{Offset: -0.02},
			expected: []inputGroup{
				{first: 0, last: 0, shift: -0.02, length: 1.48},
				{first: 1, last: 1, base: 7.5, seek: 7.48, length: 2},
			},
		},
		{
			name:  "a segment earlier in the source than the one before it (reel render: a teaser first) is another input",
			input: []Segment{{Start: 20, End: 22}, {Start: 1, End: 2}, {Start: 2.5, End: 3}},
			expected: []inputGroup{
				{first: 0, last: 0, base: 19.5, seek: 19.5, length: 3},
				{first: 1, last: 2, length: 3.5},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := groupSegments(tt.input, tt.opts)
			require.Len(t, got, len(tt.expected))

			for i, g := range got {
				want := tt.expected[i]
				assert.Equal(t, [2]int{want.first, want.last}, [2]int{g.first, g.last}, "group %d", i)
				assert.InDelta(t, want.base, g.base, 1e-9, "base of group %d", i)
				assert.InDelta(t, want.seek, g.seek, 1e-9, "seek of group %d", i)
				assert.InDelta(t, want.length, g.length, 1e-9, "length of group %d", i)
				assert.InDelta(t, want.shift, g.shift, 1e-9, "shift of group %d", i)
			}
		})
	}
}

// TestGroupSegmentsBackwardLimit: groups that go back in the source are never merged, the limit is not kept then.
func TestGroupSegmentsBackwardLimit(t *testing.T) {
	t.Parallel()

	segments := make([]Segment, 0, maxCutInputs+2)
	for i := range maxCutInputs + 2 {
		start := 100 - 10*float64(i)
		segments = append(segments, Segment{Start: start, End: start + 1})
	}

	got := groupSegments(segments, RenderOptions{})
	require.Len(t, got, len(segments))

	for i, g := range got {
		assert.Equal(t, [2]int{i, i}, [2]int{g.first, g.last})
	}
}

// TestGroupSegmentsLimit: many far segments are merged where the gaps are the shortest, down to maxCutInputs inputs.
func TestGroupSegmentsLimit(t *testing.T) {
	t.Parallel()

	// Segments 10 s apart (gaps of 9 s), but 5 and 9 start 2 s earlier: the gaps before them are the shortest (7 s).
	segments := make([]Segment, 0, 12)
	for i := range 12 {
		start := 10 * float64(i)
		if i == 5 || i == 9 {
			start -= 2
		}

		segments = append(segments, Segment{Start: start, End: start + 1})
	}

	got := groupSegments(segments, RenderOptions{})
	require.Len(t, got, maxCutInputs)

	covered := 0
	for i, g := range got {
		if i > 0 {
			assert.Equal(t, got[i-1].last+1, g.first, "the groups follow one another")
		}

		covered += g.last - g.first + 1
	}

	assert.Equal(t, len(segments), covered)
	assert.Equal(t, [2]int{4, 5}, [2]int{got[2].first, got[2].last}, "the shortest gap is decoded through")
}

// TestInputLimit: the number of inputs comes from the memory of their decoders (the review measured 2.2 GB of RSS for
// 8 inputs of 4K 10-bit HEVC, 1.4 GB for 8 of 4K 8-bit H.264).
func TestInputLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    MediaInfo
		expected int
	}{
		{name: "not probed", input: MediaInfo{}, expected: maxCutInputs},
		{name: "4K 8-bit H.264", input: MediaInfo{Width: 3840, Height: 2160, PixelFormat: videoPixFmt}, expected: 7},
		{name: "4K 10-bit HEVC (iPhone HDR)", input: MediaInfo{Width: 2160, Height: 3840, PixelFormat: tenBit}, expected: 4},
		{name: "4K 10-bit, hardware layout", input: MediaInfo{Width: 3840, Height: 2160, PixelFormat: "p010le"}, expected: 4},
		{name: "1080p", input: MediaInfo{Width: 1080, Height: 1920, PixelFormat: "yuvj420p"}, expected: maxCutInputs},
		{name: "8K 10-bit: at least two", input: MediaInfo{Width: 7680, Height: 4320, PixelFormat: tenBit}, expected: minCutInputs},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, inputLimit(tt.input.Frame()))
		})
	}
}

// TestGroupSegmentsMemory: twelve far segments of a 4K 10-bit source are decoded by four inputs.
func TestGroupSegmentsMemory(t *testing.T) {
	t.Parallel()

	segments := make([]Segment, 0, 12)
	for i := range 12 {
		segments = append(segments, Segment{Start: 10 * float64(i), End: 10*float64(i) + 1})
	}

	hdr := MediaInfo{Width: 2160, Height: 3840, PixelFormat: tenBit}
	assert.Len(t, groupSegments(segments, RenderOptions{Source: hdr.Frame()}), 4)
	assert.Len(t, groupSegments(segments, RenderOptions{}), maxCutInputs)
}

func TestCutInputArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    []inputGroup
		expected []string
	}{
		{
			name:     "the whole source: as before",
			input:    []inputGroup{{}},
			expected: inputArgs(testVideo),
		},
		{
			name:  "groups: each input seeked and bounded, its decoder with two threads",
			input: []inputGroup{{length: 3.5}, {seek: 9.48, length: 4.02}},
			expected: concat(
				[]string{threadsFlag, groupThreads, durationFlag, "3.500000"}, inputArgs(testVideo),
				[]string{threadsFlag, groupThreads, seekFlag, "9.480000", durationFlag, "4.020000"}, inputArgs(testVideo),
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, cutInputArgs(testVideo, tt.input))
		})
	}
}
